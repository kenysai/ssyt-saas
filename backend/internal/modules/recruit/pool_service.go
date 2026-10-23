package recruit

import (
	"context"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/jackc/pgx/v5"
)

// PoolStats are the figures of the talent pool page, within the recruitment data scope. "This month" is the
// business (Beijing) month, not the server's.
func (s *Service) PoolStats(ctx context.Context) (PoolStats, error) {
	from, to := businessMonth(time.Now())
	return s.repo.PoolStats(ctx, from, to)
}

// businessMonth is the month of an instant in the business time zone: its first instant and the first instant of
// the next month.
func businessMonth(now time.Time) (from, to time.Time) {
	y, m, _ := now.In(bizdate.Zone).Date()
	from = time.Date(y, m, 1, 0, 0, 0, 0, bizdate.Zone)
	return from, from.AddDate(0, 1, 0)
}

// EditPool changes the reserve fields of a candidate in the pool (reason, direction, tags, note) and writes what
// changed to its timeline. When the cleaned values equal the stored ones nothing is written.
func (s *Service) EditPool(ctx context.Context, actor Actor, id int, req *PoolEditInput) (*CandidateDetail, error) {
	err := s.repo.InTx(ctx, func(tx pgx.Tx) error {
		row, err := s.repo.LockCandidate(ctx, tx, id, stateAny)
		if err != nil {
			return err
		}
		if row.DeletedAt != nil {
			return ErrInTrash
		}
		if row.Scope != ScopePool {
			return ErrNotInPool
		}
		cur, err := s.repo.PoolFields(ctx, tx, id)
		if err != nil {
			return err
		}
		patch, changes, err := EditPool(cur, *req)
		if err != nil {
			return err
		}
		if len(changes) == 0 {
			return nil
		}
		if err := s.repo.UpdatePoolFields(ctx, tx, id, patch); err != nil {
			return err
		}
		return s.repo.AddTimelineEvent(ctx, tx, TimelineEvent{
			CandidateID: id, Type: EventInfoUpdated, Content: infoUpdatedContent(changes), Operator: &actor.ID,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetCandidate(ctx, s.repo.pool, id)
}
