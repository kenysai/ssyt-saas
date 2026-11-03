package employee

import (
	"context"
	"fmt"
	"strings"
	"time"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/jackc/pgx/v5"
)

type techStackTarget struct {
	ID        int
	TechStack []string
}

// techStackTargets reads the employees an import row with a role may touch, grouped by name.
func (r *Repository) techStackTargets(ctx context.Context, names []string) (map[string][]*techStackTarget, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, tech_stack FROM employees WHERE deleted_at IS NULL AND name = ANY($1)`, names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byName := map[string][]*techStackTarget{}
	for rows.Next() {
		t := &techStackTarget{}
		var name string
		if err := rows.Scan(&t.ID, &name, &t.TechStack); err != nil {
			return nil, err
		}
		byName[name] = append(byName[name], t)
	}
	return byName, rows.Err()
}

// setTechStack writes only the tech stack (the full update would also reset columns the import does not carry).
func (r *Repository) setTechStack(ctx context.Context, id int, stack []string) error {
	_, err := r.pool.Exec(ctx, `UPDATE employees SET tech_stack = $2, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id, stack)
	if err == pgx.ErrNoRows {
		return ErrEmployeeNotFound
	}
	return err
}

// importRoleRow handles an import row that carries a role: it never creates or changes an employee, it only merges
// the tech stack mapped from the role into the one existing employee with that name. A role that maps to nothing
// (QA, product ...) or adds nothing new is skipped.
func (s *Service) importRoleRow(ctx context.Context, row *ImportEmployeeRow, byName map[string][]*techStackTarget, scope ImportScope, changedBy string, result *ImportResult) {
	name := NormalizeRoleName(row.Name)
	r := ImportResultRow{Name: name}
	fail := func(err error) {
		r.fail(err)
		result.Errors++
		result.Rows = append(result.Rows, r)
	}
	list := byName[name]
	if len(list) > 1 {
		fail(ErrImportNameAmbiguous.With("name", name))
		return
	}
	if len(list) == 0 {
		fail(ErrImportEmployeeNotFound)
		return
	}
	target := list[0]

	if scope.DataScope == "own" || (scope.DataScope == "department" && !s.IsEmployeeInDepartments(ctx, target.ID, scope.DepartmentIDs)) {
		fail(apperrors.Forbidden)
		return
	}

	merged, added := mergeTechStack(target.TechStack, append(row.TechStack, TechStackForRole(row.Role)...))
	if len(added) == 0 {
		r.Action = "skipped"
		result.Skipped++
		result.Rows = append(result.Rows, r)
		return
	}
	if err := s.repo.setTechStack(ctx, target.ID, merged); err != nil {
		fail(err)
		return
	}
	s.repo.CreateAuditLog(ctx, &AuditLog{
		EmployeeID: target.ID, Action: "update", FieldName: "tech_stack",
		OldValue: strings.Join(target.TechStack, ","), NewValue: strings.Join(merged, ","),
		ChangedBy: changedBy, ChangedAt: time.Now(), Remark: fmt.Sprintf("import by role %q", row.Role),
	})
	target.TechStack = merged // a later row of the same person merges on top
	r.Action = "updated"
	result.Updated++
	result.Rows = append(result.Rows, r)
}
