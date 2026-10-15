package audit

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sink stores events. A batch is all-or-nothing, so a failed Write can be retried without duplicates.
type Sink interface {
	Write(ctx context.Context, events []Event) error
}

// PoolSink writes to audit_events through a pgx pool.
type PoolSink struct {
	Pool *pgxpool.Pool
}

const insertSQL = `INSERT INTO audit_events
	(occurred_at, category, action, outcome, user_id, user_name, employee_id, roles, data_scope, ip, user_agent,
	 request_id, method, route, path, query, resource, resource_id, status, duration_ms, repeat_count, summary, details)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::inet,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23::jsonb)`

// Write inserts the events in one transaction and one round trip of statements.
func (s *PoolSink) Write(ctx context.Context, events []Event) error {
	if len(events) == 0 {
		return nil
	}
	if len(events) == 1 {
		args, err := insertArgs(events[0])
		if err != nil {
			return err
		}
		_, err = s.Pool.Exec(ctx, insertSQL, args...)
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	for _, ev := range events {
		args, err := insertArgs(ev)
		if err != nil {
			return err
		}
		batch.Queue(insertSQL, args...)
	}
	br := tx.SendBatch(ctx, batch)
	for range events {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func insertArgs(ev Event) ([]any, error) {
	var details any
	if len(ev.Details) > 0 {
		raw, err := json.Marshal(ev.Details)
		if err != nil {
			return nil, err
		}
		details = string(raw)
	}
	var emp any
	if ev.EmployeeID > 0 {
		emp = ev.EmployeeID
	}
	var ip any
	if addr, err := netip.ParseAddr(strings.TrimSpace(ev.IP)); err == nil {
		ip = addr.WithZone("").String()
	}
	roles := ev.Roles
	if roles == nil {
		roles = []string{}
	}
	var status any
	if ev.Status > 0 {
		status = ev.Status
	}
	repeat := ev.RepeatCount
	if repeat < 1 {
		repeat = 1
	}
	return []any{
		ev.OccurredAt.UTC(), ev.Category, ev.Action, ev.Outcome, nullable(ev.UserID), nullable(ev.UserName), emp, roles,
		nullable(ev.DataScope), ip, nullable(ev.UserAgent), nullable(ev.RequestID), nullable(ev.Method), nullable(ev.Route),
		nullable(ev.Path), nullable(ev.Query), nullable(ev.Resource), nullable(ev.ResourceID), status, ev.DurationMS, repeat,
		nullable(ev.Summary), details,
	}, nil
}
