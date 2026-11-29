package wecom

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"github.com/jackc/pgx/v5"
)

// LinkEmployeeChange is the reviewer's answer to "this new WeCom member is somebody we already have". The staged
// create becomes a conflict against the chosen local employee: the same review the sync stages for a matched member,
// so the fields (and the departments) are shown and approved as usual instead of creating a second record.
//
// It refuses a change that is not a pending employee create, an employee that does not exist, and a pair that is
// already linked to something else — a link is a unique fact, not a suggestion.
func (s *OrgSyncService) LinkEmployeeChange(ctx context.Context, changeID, employeeID int) (*PendingChange, error) {
	change, err := s.getPendingChangeByID(ctx, changeID)
	if err != nil {
		return nil, err
	}
	if change == nil || change.EntityType != "employee" {
		return nil, ErrChangeNotFound
	}
	if change.Status != PendingChangeStatusPending {
		return nil, ErrChangeReviewed
	}
	if change.ChangeType != PendingChangeCreate {
		return nil, ErrChangeNotLinkable
	}

	var linkedTo *string
	err = s.pool.QueryRow(ctx,
		`SELECT wecom_userid FROM employees WHERE id = $1 AND deleted_at IS NULL`, employeeID).Scan(&linkedTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLinkTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	if linkedTo != nil && *linkedTo != "" && *linkedTo != change.WecomID {
		return nil, ErrSyncTargetTaken
	}
	if other, err := s.getEmployeeByWxUserID(ctx, change.WecomID); err != nil {
		return nil, err
	} else if other != 0 && other != employeeID {
		return nil, ErrSyncTargetTaken
	}

	var user client.UserResponse
	if err := json.Unmarshal([]byte(change.ProposedData), &user); err != nil {
		return nil, err
	}
	current, err := s.getEmployeeCurrent(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	diffFields := diffEmployee(user, current, true) // matched by hand, not by the WeCom userid
	if departmentSetDiffers, err := s.departmentSetDiffers(ctx, employeeID, user.Department); err == nil && departmentSetDiffers {
		diffFields = append(diffFields, "department")
	}

	// The guard in the UPDATE is the race: a second link (or an approval) of the same change finds nothing to update.
	tag, err := s.pool.Exec(ctx, `
		UPDATE wecom_sync_pending_changes
		SET change_type = 'conflict', local_entity_id = $2, current_data = $3, diff_fields = $4
		WHERE id = $1 AND status = 'pending' AND change_type = 'create' AND entity_type = 'employee'`,
		changeID, employeeID, current, diffFields)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrChangeReviewed
	}
	return s.getPendingChangeByID(ctx, changeID)
}
