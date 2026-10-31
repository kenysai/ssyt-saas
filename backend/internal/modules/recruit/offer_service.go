package recruit

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// linkValidity is how long a generated offer link works.
const linkValidity = 7 * 24 * time.Hour

// offerOp runs fn in a transaction with the candidate locked first and then the offer (the same order in every
// offer operation, so two of them cannot deadlock). The candidate must be live and inside the request's scope.
func (s *Service) offerOp(ctx context.Context, candidateID, offerID int, fn func(tx pgx.Tx, cand *candidateRow, o *offerRow) error) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		cand, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive)
		if err != nil {
			return err
		}
		o, err := s.repo.LockOffer(ctx, tx, candidateID, offerID)
		if err != nil {
			return err
		}
		return fn(tx, cand, o)
	})
}

// useIssuer reads the company an offer is issued in; errInactive is the error for a company that is missing or
// disabled (it differs by operation).
func (s *Service) useIssuer(ctx context.Context, tx pgx.Tx, companyID int, errInactive error) (*issuer, error) {
	c, err := s.repo.LockIssuer(ctx, tx, companyID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errInactive
	}
	return c, nil
}

// checkWorkplace refuses a workplace that is missing or not enabled. Any workplace may be chosen, whatever its
// company or client: an offer to a 我司 company can name a workplace at a client's site.
func (s *Service) checkWorkplace(ctx context.Context, tx pgx.Tx, f offerFields) error {
	if f.WorkplaceID == nil {
		return nil
	}
	ok, err := s.repo.WorkplaceUsable(ctx, tx, *f.WorkplaceID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrOfferWorkplaceInvalid
	}
	return nil
}

// ListOffers lists a candidate's offers, newest first.
func (s *Service) ListOffers(ctx context.Context, candidateID int) ([]Offer, error) {
	if err := s.repo.requireLive(ctx, candidateID); err != nil {
		return nil, err
	}
	return s.repo.ListOffers(ctx, candidateID)
}

// CreateOffer writes a draft for a candidate of the pipeline. Several drafts may exist (the screen offers one at a time).
func (s *Service) CreateOffer(ctx context.Context, actor Actor, candidateID int, in *OfferInput) (*Offer, error) {
	var id int
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		cand, err := s.repo.LockCandidate(ctx, tx, candidateID, stateLive)
		if err != nil {
			return err
		}
		if cand.Scope == ScopePool {
			return ErrOfferPool
		}
		if !in.CompanyID.Set || in.CompanyID.Value == nil {
			return ErrOfferCompanyRequired
		}
		f, err := applyOfferInput(newOfferFields(), in)
		if err != nil {
			return err
		}
		company, err := s.useIssuer(ctx, tx, f.CompanyID, ErrOfferCompanyInactive)
		if err != nil {
			return err
		}
		if err := s.checkWorkplace(ctx, tx, f); err != nil {
			return err
		}
		id, err = s.repo.InsertOffer(ctx, tx, candidateID, company.DisplayName, f, actor.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, id)
}

// UpdateOffer changes the fields that were sent of a draft.
func (s *Service) UpdateOffer(ctx context.Context, actor Actor, candidateID, offerID int, in *OfferInput) (*Offer, error) {
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, _ *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferEdit); err != nil {
			return err
		}
		f, err := applyOfferInput(o.offerFields, in)
		if err != nil {
			return err
		}
		companyName := o.CompanyName
		if in.CompanyID.Set {
			company, err := s.useIssuer(ctx, tx, f.CompanyID, ErrOfferCompanyInactiveEdit)
			if err != nil {
				return err
			}
			companyName = company.DisplayName
		}
		// a workplace is checked when it was sent, or when the company moved (it may not follow the offer)
		if in.WorkplaceID.Set || f.CompanyID != o.CompanyID {
			if err := s.checkWorkplace(ctx, tx, f); err != nil {
				return err
			}
		}
		return s.repo.UpdateOffer(ctx, tx, o.ID, companyName, f)
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, offerID)
}

// DeleteOffer removes a draft.
func (s *Service) DeleteOffer(ctx context.Context, candidateID, offerID int) error {
	return s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, _ *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferDelete); err != nil {
			return err
		}
		return s.repo.DeleteOffer(ctx, tx, o.ID)
	})
}

// SendOffer turns a draft into a sent offer: the company as it is now is frozen into the offer. Two requests
// sending the same draft at once: the offer row lock lets one through, the other finds it sent (409).
func (s *Service) SendOffer(ctx context.Context, actor Actor, candidateID, offerID int) (*Offer, error) {
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, cand *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferSend); err != nil {
			return err
		}
		if cand.Scope == ScopePool {
			return ErrOfferCandidateUnavailable
		}
		if o.SalaryValue == nil || *o.SalaryValue <= 0 { // a letter with no salary prints "—"
			return invalid("salary_value", "发出 Offer 前必须填写大于 0 的月薪")
		}
		company, err := s.useIssuer(ctx, tx, o.CompanyID, ErrOfferCompanyInactiveSend)
		if err != nil {
			return err
		}
		if err := s.repo.MarkSent(ctx, tx, o.ID, company.snapshot()); err != nil {
			return err
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: candidateID, Type: EventOfferSent, Content: offerSentContent(o.Position, o.SalaryText), Operator: &actor.ID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, offerID)
}

// GenerateOfferLink makes a new link for a sent offer. The previous link stops working at once and the failed
// guesses start over. The token is returned here and nowhere else: only its hash is stored.
func (s *Service) GenerateOfferLink(ctx context.Context, candidateID, offerID int) (*OfferLink, error) {
	var link *OfferLink
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, cand *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferGenerateLink); err != nil {
			return err
		}
		if cand.Scope == ScopePool {
			return ErrOfferCandidateUnavailable
		}
		if !isElevenDigits(cand.Phone) {
			return ErrOfferPhoneUnusable
		}
		token, hash, err := newOfferToken()
		if err != nil {
			return fmt.Errorf("new offer token: %w", err)
		}
		expires := time.Now().Add(linkValidity)
		if err := s.repo.SetLink(ctx, tx, o.ID, hash, expires); err != nil {
			return err
		}
		link = &OfferLink{Link: offerLinkPath + token, ExpiresAt: expires}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return link, nil
}

// AcceptOffer records that the candidate accepted (HR marks it): the candidate becomes 待入职. No decision time
// and no signature: only the candidate's own acceptance through the link has those.
func (s *Service) AcceptOffer(ctx context.Context, actor Actor, candidateID, offerID int) (*Offer, error) {
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, cand *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferHRAccept); err != nil {
			return err
		}
		if cand.Scope == ScopePool {
			return ErrOfferCandidateUnavailable
		}
		if err := s.repo.MarkAcceptedByHR(ctx, tx, o.ID); err != nil {
			return err
		}
		return s.recordAccepted(ctx, tx, cand, &actor.ID, offerAcceptedByHRContent)
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, offerID)
}

// recordAccepted moves the candidate to 待入职 and writes the one 'Offer已接受' event (with the status it came from
// and the one it went to) instead of a separate 状态变更 event. A candidate who is already 已入职 or 淘汰 stays as
// they are (an offer never moves anyone backwards): the event is written without a move.
func (s *Service) recordAccepted(ctx context.Context, tx pgx.Tx, cand *candidateRow, operator *string, content string) error {
	if offerKeepsStatus(cand.Status) {
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: cand.ID, Type: EventOfferAccepted, Content: content, Operator: operator})
	}
	from := cand.Status
	ch := OnOfferAccepted()
	if _, err := s.applyStatus(ctx, tx, cand, ch, statusOpts{Operator: operator, NoEvent: true}); err != nil {
		return err
	}
	return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
		CandidateID: cand.ID, Type: EventOfferAccepted, Content: content, From: string(from), To: string(ch.To), Operator: operator,
	})
}

// RejectOffer records that the candidate refused (HR marks it). move_to_rejected also moves the candidate to 淘汰
// (a reason is then required); otherwise the candidate's status stays.
func (s *Service) RejectOffer(ctx context.Context, actor Actor, candidateID, offerID int, req *RejectOfferRequest) (*Offer, error) {
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, cand *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferHRReject); err != nil {
			return err
		}
		if cand.Scope == ScopePool {
			return ErrOfferCandidateUnavailable
		}
		ch, err := OnOfferRejectedByHR(req.MoveToRejected, req.Reason, req.Note)
		if err != nil {
			return err
		}
		reason, note := trimmed(req.Reason), trimmed(req.Note)
		if err := s.repo.MarkRejectedByHR(ctx, tx, o.ID, reason, note); err != nil {
			return err
		}
		if err := s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: candidateID, Type: EventOfferRejected, Content: offerRejectedContent("候选人拒绝 Offer", reason), Operator: &actor.ID,
		}); err != nil {
			return err
		}
		if ch == nil {
			return nil
		}
		_, err = s.applyStatus(ctx, tx, cand, *ch, statusOpts{Operator: &actor.ID, Content: offerRejectedMovedContent})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, offerID)
}

// WithdrawOffer withdraws a draft or a sent offer. The link, if there is one, stays: the candidate who opens it is
// told the offer was withdrawn.
func (s *Service) WithdrawOffer(ctx context.Context, actor Actor, candidateID, offerID int) (*Offer, error) {
	err := s.offerOp(ctx, candidateID, offerID, func(tx pgx.Tx, _ *candidateRow, o *offerRow) error {
		if _, err := OfferTransition(o.Status, OfferWithdraw); err != nil {
			return err
		}
		if err := s.repo.SetOfferStatus(ctx, tx, o.ID, OfferWithdrawn); err != nil {
			return err
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: candidateID, Type: EventOfferWithdrawn, Content: offerWithdrawnContent, Operator: &actor.ID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetOffer(ctx, s.repo.pool, candidateID, offerID)
}
