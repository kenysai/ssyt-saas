package recruit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ListTrash is the recycle bin within the request's owner scope.
func (s *Service) ListTrash(ctx context.Context, f *TrashFilter) (*Page[CandidateListItem], error) {
	if err := checkPage(f.Page); err != nil {
		return nil, err
	}
	f.PageSize = clampPageSize(f.PageSize, maxTrashListPage)
	return s.repo.ListTrash(ctx, f)
}

// DeleteCandidate moves a candidate to the recycle bin.
func (s *Service) DeleteCandidate(ctx context.Context, actor Actor, id int) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateAny)
		if err != nil {
			return err
		}
		if row.DeletedAt != nil {
			return ErrAlreadyTrashed
		}
		if err := s.repo.SoftDelete(ctx, tx, id); err != nil {
			return fmt.Errorf("soft delete: %w", err)
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: EventSoftDeleted, Content: softDeletedContent(actor.Name), Operator: &actor.ID,
		})
	})
}

// restore takes one candidate out of the recycle bin. A number that a live candidate now holds blocks it.
func (s *Service) restore(ctx context.Context, actor Actor, id int, batch bool) error {
	return s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateAny)
		if err != nil {
			return err
		}
		if row.DeletedAt == nil {
			return ErrNotInTrash
		}
		if !IsPlaceholderPhone(row.Phone) {
			if taken := s.phoneTaken(ctx, row.Phone, id, true); taken != nil {
				return taken
			}
		}
		if err := s.repo.Restore(ctx, tx, id); err != nil {
			if errors.Is(err, errPhoneUnique) {
				if taken := s.phoneTaken(ctx, row.Phone, id, true); taken != nil {
					return taken
				}
			}
			return fmt.Errorf("restore: %w", err)
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: EventRestored, Content: restoredContent(actor.Name, batch), Operator: &actor.ID,
		})
	})
}

// RestoreCandidate restores one candidate and returns it.
func (s *Service) RestoreCandidate(ctx context.Context, actor Actor, id int) (*CandidateDetail, error) {
	if err := s.restore(ctx, actor, id, false); err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}

// uniqueIDs drops repeated ids, keeping the order, and rejects an empty or oversized list.
func uniqueIDs(ids []int) ([]int, error) {
	if len(ids) == 0 {
		return nil, ErrEmptyIDs
	}
	if len(ids) > maxTrashBatch {
		return nil, tooLong("ids", maxTrashBatch, "一次最多处理 1000 位候选人")
	}
	seen := make(map[int]bool, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// failureReason is the sentence a batch reports for an item it could not process; ok is false for an
// unexpected error, which aborts the batch instead.
func failureReason(err error) (string, bool) {
	var taken *PhoneTakenError
	switch {
	case errors.As(err, &taken):
		return taken.Error(), true
	case errors.Is(err, ErrCandidateNotFound):
		return "候选人不存在", true
	case errors.Is(err, ErrNotInTrash), errors.Is(err, ErrNeedTrashFirst):
		return ErrNotInTrash.Error(), true
	}
	return "", false
}

// RestoreBatch restores each listed candidate on its own; one that cannot be restored is reported and does not
// stop the others.
func (s *Service) RestoreBatch(ctx context.Context, actor Actor, ids []int) (*RestoreResult, error) {
	ids, err := uniqueIDs(ids)
	if err != nil {
		return nil, err
	}
	res := &RestoreResult{RequestedCount: len(ids), Failures: []Failure{}}
	for _, id := range ids {
		name := s.nameOf(ctx, id)
		err := s.restore(ctx, actor, id, true)
		if err == nil {
			res.Restored++
			continue
		}
		reason, ok := failureReason(err)
		if !ok {
			return nil, err
		}
		res.Failures = append(res.Failures, Failure{ID: id, Name: name, Reason: reason})
	}
	res.Failed = len(res.Failures)
	res.OK = res.Failed == 0
	return res, nil
}

// nameOf is the name to show next to a failure: the candidate's, when the request may see it.
func (s *Service) nameOf(ctx context.Context, id int) *string {
	name, err := s.repo.VisibleName(ctx, id)
	if err != nil {
		return nil
	}
	return name
}

// purge deletes one trashed candidate for good.
func (s *Service) purge(ctx context.Context, id int) error {
	var fileKey string
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateAny)
		if err != nil {
			return err
		}
		if row.DeletedAt == nil {
			return ErrNeedTrashFirst
		}
		if fileKey, err = s.repo.Purge(ctx, tx, id); err != nil {
			return fmt.Errorf("purge: %w", err)
		}
		return nil
	})
	if err == nil {
		s.deleteResumeFile(fileKey)
	}
	return err
}

// PurgeCandidate deletes one candidate for good; it has to be in the recycle bin already.
func (s *Service) PurgeCandidate(ctx context.Context, id int) error { return s.purge(ctx, id) }

func (s *Service) purgeAll(ctx context.Context, ids []int) (*PurgeResult, error) {
	res := &PurgeResult{RequestedCount: len(ids), Failures: []Failure{}}
	for _, id := range ids {
		name := s.nameOf(ctx, id)
		err := s.purge(ctx, id)
		if err == nil {
			res.DeletedCount++
			continue
		}
		reason, ok := failureReason(err)
		if !ok {
			return nil, err
		}
		res.Failures = append(res.Failures, Failure{ID: id, Name: name, Reason: reason})
	}
	res.FailedCount = len(res.Failures)
	res.OK = res.FailedCount == 0
	return res, nil
}

// PurgeBatch deletes the listed trashed candidates for good, each on its own.
func (s *Service) PurgeBatch(ctx context.Context, ids []int) (*PurgeResult, error) {
	ids, err := uniqueIDs(ids)
	if err != nil {
		return nil, err
	}
	return s.purgeAll(ctx, ids)
}

// EmptyTrash deletes everything in the recycle bin that the request may see.
func (s *Service) EmptyTrash(ctx context.Context) (*PurgeResult, error) {
	ids, err := s.repo.TrashedIDs(ctx)
	if err != nil {
		return nil, err
	}
	return s.purgeAll(ctx, ids)
}
