//go:build integration

package apitest

import (
	"errors"
	"strconv"
	"testing"

	"github.com/dgt-saas/backend/internal/modules/wecom"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/testutil"
)

func TestWeComErrorCodes(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	organizer := env.Employee(t, "组织者")
	noWeCom := env.Employee(t, "没有企业微信")
	approved := env.QueryInt(t, `INSERT INTO approval_instances (business_type, business_id, approval_status, title)
		VALUES ('leave', 1, 'approved', '已批') RETURNING id`)
	completed := env.QueryInt(t, `INSERT INTO calendar_events (title, organizer_id, start_time, end_time, status)
		VALUES ('已完成', $1, NOW(), NOW(), 'completed') RETURNING id`, organizer)
	run := env.QueryInt(t, `INSERT INTO wecom_sync_records (sync_type, status) VALUES ('department', 'completed') RETURNING id`)
	reviewed := env.QueryInt(t, `INSERT INTO wecom_sync_pending_changes (sync_record_id, entity_type, wecom_id, change_type, proposed_data, status)
		VALUES ($1, 'department', '7', 'create', '{}', 'approved') RETURNING id`, run)
	approval := map[string]any{"initiator_id": organizer, "title": "请假", "business_id": 1, "business_type": "leave"}
	event := map[string]any{"title": "周会", "organizer_id": organizer, "start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z"}
	with := func(m map[string]any, k string, v any) map[string]any {
		out := map[string]any{}
		for kk, vv := range m {
			out[kk] = vv
		}
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
		return out
	}
	fingerprint := func() int {
		return env.QueryInt(t, `SELECT (SELECT count(*) FROM approval_instances) * 1000 + (SELECT count(*) FROM calendar_events) * 100 +
			(SELECT count(*) FROM calendar_events WHERE status = 'cancelled') * 10 + (SELECT count(*) FROM wecom_sync_pending_changes WHERE status = 'pending')`)
	}
	before := fingerprint()

	runCoded(t, env, []coded{
		{name: "anonymous", id: testutil.Anonymous, method: "GET", path: "/api/wecom/approvals", status: 401, code: "UNAUTHORIZED"},
		{name: "no permission", id: testutil.User("t-none"), method: "POST", path: "/api/wecom/approvals", body: approval, status: 403, code: "FORBIDDEN"},

		// approvals
		{name: "approval not JSON", method: "POST", path: "/api/wecom/approvals", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "approval without initiator", method: "POST", path: "/api/wecom/approvals", body: with(approval, "initiator_id", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "initiator_id"}},
		{name: "approval without title", method: "POST", path: "/api/wecom/approvals", body: with(approval, "title", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "title"}},
		{name: "approval without business id", method: "POST", path: "/api/wecom/approvals", body: with(approval, "business_id", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "business_id"}},
		{name: "approval without business type", method: "POST", path: "/api/wecom/approvals", body: with(approval, "business_type", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "business_type"}},
		{name: "unknown initiator", method: "POST", path: "/api/wecom/approvals", body: with(approval, "initiator_id", 999999),
			status: 400, code: "WECOM_INITIATOR_NOT_FOUND"},
		{name: "initiator without WeCom", method: "POST", path: "/api/wecom/approvals", body: with(approval, "initiator_id", noWeCom),
			status: 400, code: "WECOM_INITIATOR_NOT_BOUND"},
		{name: "approval id", method: "GET", path: "/api/wecom/approvals/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "unknown approval", method: "GET", path: "/api/wecom/approvals/999999", status: 404, code: "WECOM_APPROVAL_NOT_FOUND"},
		{name: "cancel unknown approval", method: "PUT", path: "/api/wecom/approvals/999999/cancel", status: 404, code: "WECOM_APPROVAL_NOT_FOUND"},
		{name: "cancel a decided approval", method: "PUT", path: "/api/wecom/approvals/" + itoa(approved) + "/cancel", status: 409, code: "WECOM_APPROVAL_NOT_PENDING"},

		// calendar
		{name: "event without title", method: "POST", path: "/api/wecom/calendar/events", body: with(event, "title", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "title"}},
		{name: "event without organizer", method: "POST", path: "/api/wecom/calendar/events", body: with(event, "organizer_id", nil),
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "organizer_id"}},
		{name: "event start time", method: "POST", path: "/api/wecom/calendar/events", body: with(event, "start_time", "tomorrow"),
			status: 400, code: "WECOM_EVENT_TIME_INVALID", details: map[string]any{"field": "start_time"}},
		{name: "event end time", method: "POST", path: "/api/wecom/calendar/events", body: with(event, "end_time", "later"),
			status: 400, code: "WECOM_EVENT_TIME_INVALID", details: map[string]any{"field": "end_time"}},
		{name: "update a completed event", method: "PUT", path: "/api/wecom/calendar/events/" + itoa(completed), body: event,
			status: 409, code: "WECOM_EVENT_COMPLETED"},
		{name: "event id", method: "GET", path: "/api/wecom/calendar/events/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "unknown event", method: "GET", path: "/api/wecom/calendar/events/999999", status: 404, code: "WECOM_EVENT_NOT_FOUND"},
		{name: "update unknown event", method: "PUT", path: "/api/wecom/calendar/events/999999", body: event, status: 404, code: "WECOM_EVENT_NOT_FOUND"},
		{name: "cancel unknown event", method: "PUT", path: "/api/wecom/calendar/events/999999/cancel", status: 404, code: "WECOM_EVENT_NOT_FOUND"},
		{name: "complete unknown event", method: "PUT", path: "/api/wecom/calendar/events/999999/complete", status: 404, code: "WECOM_EVENT_NOT_FOUND"},
		{name: "cancel a completed event", method: "PUT", path: "/api/wecom/calendar/events/" + itoa(completed) + "/cancel", status: 409, code: "WECOM_EVENT_COMPLETED"},
		{name: "attendee employee id", method: "DELETE", path: "/api/wecom/calendar/events/" + itoa(completed) + "/attendees/abc", status: 400,
			code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "employee_id"}},
		{name: "upcoming without employee", method: "GET", path: "/api/wecom/calendar/upcoming", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "employee_id"}},
		{name: "upcoming employee id", method: "GET", path: "/api/wecom/calendar/upcoming?employee_id=x", status: 400, code: "REQUEST_PARAM_INVALID",
			details: map[string]any{"param": "employee_id"}},

		// notifications
		{name: "notification without content", method: "POST", path: "/api/wecom/notifications", body: map[string]any{"title": "x"},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "content"}},
		{name: "unknown notification", method: "GET", path: "/api/wecom/notifications/999999", status: 404, code: "WECOM_NOTIFICATION_NOT_FOUND"},

		// organization sync
		{name: "change id", method: "GET", path: "/api/wecom/sync/pending/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "unknown change", method: "GET", path: "/api/wecom/sync/pending/999999", status: 404, code: "WECOM_CHANGE_NOT_FOUND"},
		{name: "approve unknown change", method: "POST", path: "/api/wecom/sync/pending/999999/approve", status: 404, code: "WECOM_CHANGE_NOT_FOUND"},
		{name: "reject unknown change", method: "POST", path: "/api/wecom/sync/pending/999999/reject", status: 404, code: "WECOM_CHANGE_NOT_FOUND"},
		{name: "approve a reviewed change", method: "POST", path: "/api/wecom/sync/pending/" + itoa(reviewed) + "/approve", status: 409,
			code: "WECOM_CHANGE_ALREADY_REVIEWED"},
		{name: "reject a reviewed change", method: "POST", path: "/api/wecom/sync/pending/" + itoa(reviewed) + "/reject", status: 409,
			code: "WECOM_CHANGE_ALREADY_REVIEWED"},
		{name: "approve all without run", method: "POST", path: "/api/wecom/sync/pending/approve-all-new", body: map[string]any{},
			status: 400, code: "REQUEST_FIELD_REQUIRED", details: map[string]any{"field": "sync_record_id"}},
		{name: "sync record id", method: "GET", path: "/api/wecom/sync/records/abc", status: 400, code: "REQUEST_PARAM_INVALID", details: map[string]any{"param": "id"}},
		{name: "unknown sync record", method: "GET", path: "/api/wecom/sync/records/999999", status: 404, code: "WECOM_SYNC_RECORD_NOT_FOUND"},
		{name: "map onto an unknown department", method: "PUT", path: "/api/wecom/sync/department-map",
			body: map[string]any{"changes": []map[string]any{{"wx_dept_id": 55, "department_id": 999999}}}, status: 400, code: "WECOM_LOCAL_DEPARTMENT_NOT_FOUND"},
		{name: "map an invalid WeCom department", method: "PUT", path: "/api/wecom/sync/department-map",
			body: map[string]any{"changes": []map[string]any{{"wx_dept_id": 0, "department_id": nil}}}, status: 400, code: "WECOM_DEPARTMENT_INVALID",
			details: map[string]any{"id": float64(0)}},
		{name: "department map not JSON", method: "PUT", path: "/api/wecom/sync/department-map", body: "{nope", status: 400, code: "REQUEST_BODY_INVALID"},
		{name: "department diff not JSON", method: "POST", path: "/api/wecom/sync/department-diff", body: "[", status: 400, code: "REQUEST_BODY_INVALID"},
	})

	if after := fingerprint(); after != before {
		t.Errorf("refused requests changed approvals, events or the review queue: %d, want %d", after, before)
	}
}

// A queue filter on a kind the user may not handle is refused with FORBIDDEN.
func TestWeComQueueFilterOnAForbiddenKindIsForbidden(t *testing.T) {
	env := testutil.New(t)
	emp, _, _, _ := identities(t, env)
	wantErr(t, env.Do(t, emp, "GET", "/api/wecom/sync/pending?entity_type=department", nil), 403, "FORBIDDEN")
}

// Approving a staged change whose local record went away, changed, or got linked elsewhere is a 409 with its own
// code (before: 409 CONFLICT for a deleted one, 500 for the other two), and nothing is written.
func TestWeComApprovingAChangeWhoseTargetMovedOnIs409(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)

	// taken: the local department matched by name got linked to another WeCom department first
	root := env.Department(t, "公司", 0)
	svc := newDirectoryService(t, env, `[{"id":1,"name":"公司","parentid":0}]`, nil)
	if _, err := svc.SyncDepartments(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncDepartments: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "department", "1")
	env.Exec(t, `UPDATE departments SET wx_dept_id = 99 WHERE id = $1`, root)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil), 409, "WECOM_SYNC_TARGET_TAKEN")

	// deleted: the same department, now soft-deleted
	env.Exec(t, `UPDATE departments SET wx_dept_id = NULL, deleted_at = NOW() WHERE id = $1`, root)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil), 409, "WECOM_SYNC_TARGET_DELETED")
	if n := env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes WHERE id = $1 AND status = 'pending'`, id); n != 1 {
		t.Error("a refused approval reviewed the change")
	}

	// changed: a proposed unlink of an employee that has since been linked to another WeCom user
	dept := env.Department(t, "研发", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, dept)
	emp := env.Employee(t, "某人", dept)
	env.Exec(t, `UPDATE employees SET wecom_userid = 'gone-user' WHERE id = $1`, emp)
	svc = newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"someone-else","name":"别人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, _, _ = pendingFor(t, env, "employee", "gone-user")
	env.Exec(t, `UPDATE employees SET wecom_userid = 'now-linked-elsewhere' WHERE id = $1`, emp)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil), 409, "WECOM_SYNC_TARGET_CHANGED")
	if n := env.QueryInt(t, `SELECT count(*) FROM employees WHERE id = $1 AND wecom_userid = 'now-linked-elsewhere'`, emp); n != 1 {
		t.Error("a refused approval changed the employee")
	}
}

// A new WeCom member cannot be created when no company is the WeCom-synced one: 409 instead of 500.
func TestWeComApprovingANewMemberWithoutASyncedCompanyIs409(t *testing.T) {
	env := testutil.New(t)
	reviewer(t, env)
	dept := env.Department(t, "研发", 0)
	env.Exec(t, `UPDATE departments SET wx_dept_id = 1 WHERE id = $1`, dept)
	svc := newDirectoryService(t, env, `[{"id":1,"name":"研发","parentid":0}]`,
		map[string]string{"1": `[{"UserId":"newbie","name":"新人","department":[1],"main_department":1,"status":1}]`})
	if _, err := svc.SyncEmployees(t.Context(), "tester"); err != nil {
		t.Fatalf("SyncEmployees: %v", err)
	}
	id, _, _, _ := pendingFor(t, env, "employee", "newbie")
	env.Exec(t, `UPDATE companies SET is_wecom_synced = FALSE`)
	before := env.QueryInt(t, `SELECT count(*) FROM employees`)
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/pending/"+strconv.Itoa(id)+"/approve", nil), 409, "WECOM_NO_SYNCED_COMPANY")
	if n := env.QueryInt(t, `SELECT count(*) FROM employees`); n != before {
		t.Errorf("a refused approval created an employee")
	}
}

// The sync's own refusals (WeCom returned nothing, WeCom denied access) carry their codes.
func TestWeComSyncRefusalsHaveCodes(t *testing.T) {
	env := testutil.New(t)
	_, err := newSyncService(t, env, `[]`, nil).SyncDepartments(t.Context(), "tester")
	if !errors.Is(err, wecom.ErrSyncNoDepartments) {
		t.Errorf("no departments: err = %v, want WECOM_SYNC_NO_DEPARTMENTS", err)
	}
	_, err = newSyncService(t, env, `[{"id":1,"name":"Root","parentid":0}]`, nil).SyncEmployees(t.Context(), "tester")
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != "WECOM_SYNC_NO_MEMBERS" || appErr.HTTPStatus() != 400 {
		t.Errorf("no members: err = %v, want 400 WECOM_SYNC_NO_MEMBERS", err)
	}
}

// The callback answers WeCom's servers with codes too: a body that is not a callback, a forged one, and a delivery
// that could not be handled (500, so that WeCom retries, without the error's text).
func TestWeComCallbackErrorCodes(t *testing.T) {
	env := testutil.New(t)
	path, _ := env.WeComCallback(t, approvalEvent("SP1", "2"), false)
	wantErr(t, env.DoRaw(t, testutil.Anonymous, "POST", path, "text/xml", []byte("not xml")), 400, "WECOM_CALLBACK_INVALID")
	wantErr(t, postCallback(t, env, approvalEvent("SP1", "2"), true), 403, "WECOM_CALLBACK_REJECTED")
	wantErr(t, env.Do(t, testutil.Anonymous, "GET", "/api/wecom/callback?msg_signature=x&timestamp=1&nonce=n&echostr=bad", nil), 403, "WECOM_CALLBACK_REJECTED")
	r := postCallback(t, env, `<xml><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[change_contact]]></Event>`+
		`<ChangeType><![CDATA[update_user]]></ChangeType><UserID><![CDATA[wx-zhang]]></UserID></xml>`, false)
	wantErr(t, r, 500, "INTERNAL_ERROR")
	noLeak(t, r, "user/get", "wecom", "404")
}
