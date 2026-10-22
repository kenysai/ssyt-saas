package recruit

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/jackc/pgx/v5"
)

// The public offer link: a candidate with no account opens the link HR gave them, proves they are the person by
// typing the middle four digits of their phone number, reads the letter and accepts or declines it.
//
// What protects it:
//   - the token is 32 random bytes and only its SHA-256 is stored: nobody guesses it, and a copy of the database
//     cannot open it;
//   - the four digits are checked under the offer's row lock, and each offer allows 5 wrong guesses in total
//     (the counter is committed before the answer is sent): however many requests arrive at once, at most 5
//     guesses are compared before the link is locked, until HR generates a new one;
//   - a client address that fails 20 times an hour (spread over any number of links) is refused before anything
//     is compared (FailureLimiter); if the counter store is down this check is skipped, the per-offer lock stays;
//   - the link works for 7 days, and only while the offer is in the right state;
//   - what it answers with is the letter and nothing else.

// FailureLimiter counts the wrong guesses of one client address. Blocked says the address has used up its tries;
// Fail records one. An implementation that cannot count (its store is down) must say "not blocked".
type FailureLimiter interface {
	Blocked(ctx context.Context, ip string) bool
	Fail(ctx context.Context, ip string)
}

// LinkRequest is what a call through the link brings.
type LinkRequest struct {
	Token   string
	Phone4  string
	IP      string
	Limiter FailureLimiter // nil = no per-address limit
}

// linkGate says what a call may do with an offer in a status: readonly when it may look but not change it, or the
// error that refuses it.
type linkGate func(OfferStatus) (readonly bool, err error)

// gateRead lets a candidate look at an offer that was sent, accepted or declined; a withdrawn one is announced as
// such, anything else (a draft cannot have a link, an expired one is not used) cannot be opened.
func gateRead(st OfferStatus) (bool, error) {
	switch st {
	case OfferSent:
		return false, nil
	case OfferAccepted, OfferRejected:
		return true, nil
	case OfferWithdrawn:
		return false, ErrOfferLinkWithdrawn
	}
	return false, ErrOfferLinkUnavailable
}

func gateAction(a OfferAction) linkGate {
	return func(st OfferStatus) (bool, error) {
		_, err := OfferTransition(st, a)
		return false, err
	}
}

// checkLink applies the checks that need no phone digits, in the order the API documents: the link has not run
// out, the candidate is not in the recycle bin, the offer is in a state the call may work with.
func checkLink(lo *linkOffer, now time.Time, gate linkGate) (readonly bool, err error) {
	if lo.TokenExpiry.Before(now) {
		return false, ErrOfferLinkExpired
	}
	if lo.CandidateDeleted {
		return false, ErrOfferLinkInvalid
	}
	return gate(lo.Status)
}

// withLink is the one way into an offer through its link. gate and the phone digits are checked, prepare (the
// checks of the input that need no database) runs, the per-address limit is consulted, and then in one transaction
// the candidate and the offer are locked (the order of every offer operation), the checks are made again on the
// locked rows, the digits are compared, and run does the work. A wrong guess is counted and committed.
func (s *Service) withLink(ctx context.Context, q LinkRequest, gate linkGate, prepare func() error,
	run func(tx pgx.Tx, lo *linkOffer, cand *candidateRow, readonly bool) error) error {
	if !validOfferToken(q.Token) {
		return ErrOfferLinkInvalid
	}
	hash := hashOfferToken(q.Token)
	first, err := s.repo.LookupLink(ctx, s.repo.pool, hash, false)
	if err != nil {
		return err
	}
	if _, err := checkLink(first, time.Now(), gate); err != nil {
		return err
	}
	if !validPhone4(q.Phone4) {
		return ErrOfferPhone4Invalid // a typing mistake, not a guess: not counted
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	if q.Limiter != nil && q.Limiter.Blocked(ctx, q.IP) {
		return ErrOfferLinkTooMany
	}

	var mismatch error
	err = s.repo.InTx(ctx, func(tx pgx.Tx) error {
		cand, err := s.repo.LockCandidate(ctx, tx, first.CandidateID, stateLive)
		if errors.Is(err, ErrCandidateNotFound) {
			return ErrOfferLinkInvalid
		}
		if err != nil {
			return err
		}
		lo, err := s.repo.LookupLink(ctx, tx, hash, true) // the link may have been replaced while we waited
		if err != nil {
			return err
		}
		readonly, err := checkLink(lo, time.Now(), gate)
		if err != nil {
			return err
		}
		if lo.Attempts >= maxPhoneAttempts {
			return ErrOfferLinkLocked
		}
		if !isElevenDigits(cand.Phone) {
			return ErrOfferPhoneIncomplete
		}
		if !phoneMatches(cand.Phone, q.Phone4) {
			n, err := s.repo.BumpAttempts(ctx, tx, lo.ID)
			if err != nil {
				return err
			}
			mismatch = phoneMismatch(maxPhoneAttempts - n)
			return nil // commit the count, then answer
		}
		if lo.Attempts > 0 {
			if err := s.repo.ResetAttempts(ctx, tx, lo.ID); err != nil {
				return err
			}
		}
		return run(tx, lo, cand, readonly)
	})
	if err != nil {
		return err
	}
	if mismatch != nil {
		if q.Limiter != nil {
			q.Limiter.Fail(ctx, q.IP)
		}
		return mismatch
	}
	return nil
}

// letter is the content of the letter of an offer found by its link: the company's words come from the snapshot
// frozen when the offer was sent.
func (lo *linkOffer) letter() *OfferLetter {
	l := lo.Letter
	l.CandidateName = lo.CandidateName
	l.Status = lo.Status
	l.OfferDate = lo.CreatedAt.In(bizdate.Zone).Format("2006年01月02日")
	l.CompanyName = lo.CompanyName
	if lo.hasSnapshot {
		if lo.Snapshot.DisplayName != "" {
			l.CompanyName = lo.Snapshot.DisplayName
		}
		l.CompanyHRPhone = lo.Snapshot.HRPhone
		l.CompanyPayrollBank = lo.Snapshot.PayrollBank
		l.CompanyInternshipClause = lo.Snapshot.InternshipClause
		l.CompanyValidDays = lo.Snapshot.ValidDays
		l.CompanyDocuments = lo.Snapshot.Documents
	}
	return &l
}

// OfferLinkMeta answers before any digits are asked for: it only says whose letter this is and gives a hint of the
// phone number to type. A link that ran out or belongs to a removed candidate is as invalid here as anywhere.
func (s *Service) OfferLinkMeta(ctx context.Context, token string) (*OfferLinkMeta, error) {
	if !validOfferToken(token) {
		return nil, ErrOfferLinkInvalid
	}
	lo, err := s.repo.LookupLink(ctx, s.repo.pool, hashOfferToken(token), false)
	if err != nil {
		return nil, err
	}
	if _, err := checkLink(lo, time.Now(), func(OfferStatus) (bool, error) { return false, nil }); err != nil {
		return nil, err
	}
	l := lo.letter()
	return &OfferLinkMeta{MaskedPhone: maskPhone(lo.CandidatePhone), CompanyName: l.CompanyName, CompanyHRPhone: l.CompanyHRPhone}, nil
}

// OfferLinkVerify checks the digits and says who the letter is for. An offer already accepted or declined can be
// opened to read (Readonly).
func (s *Service) OfferLinkVerify(ctx context.Context, q LinkRequest) (*OfferLinkVerified, error) {
	var out *OfferLinkVerified
	err := s.withLink(ctx, q, gateRead, nil, func(_ pgx.Tx, lo *linkOffer, _ *candidateRow, readonly bool) error {
		out = &OfferLinkVerified{OK: true, CandidateName: lo.CandidateName, Position: lo.Letter.Position, Readonly: readonly, Status: lo.Status}
		return nil
	})
	return out, err
}

// OfferLinkDetail checks the digits and returns the letter.
func (s *Service) OfferLinkDetail(ctx context.Context, q LinkRequest) (*OfferLetter, error) {
	var out *OfferLetter
	err := s.withLink(ctx, q, gateRead, nil, func(_ pgx.Tx, lo *linkOffer, _ *candidateRow, _ bool) error {
		out = lo.letter()
		return nil
	})
	return out, err
}

// OfferLinkAccept records the candidate's acceptance with their signature. The signature is checked and cleaned
// before any digit is compared, so a bad drawing costs no guess. The candidate becomes 待入职; the operator of
// everything written is nobody (NULL): it was a candidate, not a user.
func (s *Service) OfferLinkAccept(ctx context.Context, q LinkRequest, signature string) (*OfferLinkDecision, error) {
	var clean string
	var done *OfferLinkDecision
	err := s.withLink(ctx, q, gateAction(OfferCandidateAccept),
		func() (err error) { clean, err = normalizeSignature(signature); return err },
		func(tx pgx.Tx, lo *linkOffer, cand *candidateRow, _ bool) error {
			if cand.Scope == ScopePool {
				return ErrOfferCandidateUnavailable
			}
			if err := s.repo.MarkAcceptedByCandidate(ctx, tx, lo.ID, q.IP, clean); err != nil {
				return err
			}
			done = &OfferLinkDecision{OfferID: lo.ID, CandidateID: cand.ID}
			return s.recordAccepted(ctx, tx, cand, nil, offerAcceptedByLinkContent)
		})
	return done, err
}

// OfferLinkDecline records that the candidate declined: they become 淘汰 with the reason 候选人婉拒Offer.
func (s *Service) OfferLinkDecline(ctx context.Context, q LinkRequest, reason, note string) (*OfferLinkDecision, error) {
	reason, note = trimmed(reason), trimmed(note)
	var done *OfferLinkDecision
	err := s.withLink(ctx, q, gateAction(OfferCandidateDecline),
		func() error {
			if utf8.RuneCountInString(reason) > maxRejectionReasonLen {
				return tooLong("reason", maxRejectionReasonLen, "原因不能超过 64 个字符")
			}
			if utf8.RuneCountInString(note) > maxRejectionNoteLen {
				return tooLong("note", maxRejectionNoteLen, "备注不能超过 500 个字符")
			}
			return nil
		},
		func(tx pgx.Tx, lo *linkOffer, cand *candidateRow, _ bool) error {
			if cand.Scope == ScopePool {
				return ErrOfferCandidateUnavailable
			}
			if err := s.repo.MarkDeclinedByCandidate(ctx, tx, lo.ID, q.IP, reason, note); err != nil {
				return err
			}
			done = &OfferLinkDecision{OfferID: lo.ID, CandidateID: cand.ID}
			content := offerRejectedContent(offerDeclinedByLinkPrefix, reason)
			if offerKeepsStatus(cand.Status) {
				return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: cand.ID, Type: EventOfferRejected, Content: content})
			}
			from := cand.Status
			ch := OnOfferDeclinedByCandidate(reason, note)
			if _, err := s.applyStatus(ctx, tx, cand, ch, statusOpts{NoEvent: true}); err != nil {
				return err
			}
			return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
				CandidateID: cand.ID, Type: EventOfferRejected, Content: content,
				From: string(from), To: string(ch.To),
			})
		})
	return done, err
}
