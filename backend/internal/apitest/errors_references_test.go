//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// A user can only be linked to an employee that exists (the foreign key used to answer a 500); a deleted employee
// counts as missing.
func TestUserLinkedToAMissingEmployeeIsRefused(t *testing.T) {
	env := testutil.New(t)
	gone := env.Employee(t, "已删除")
	env.Exec(t, `UPDATE employees SET deleted_at = NOW() WHERE id = $1`, gone)
	live := env.Employee(t, "在职")
	for _, id := range []int{999999, gone} {
		r := env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"name": "U", "username": "linked", "password": goodPassword, "employee_id": id})
		wantErr(t, r, 400, "AUTH_USER_EMPLOYEE_NOT_FOUND")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE username = 'linked'`); n != 0 {
		t.Fatal("a user was created")
	}
	r := env.Do(t, testutil.Admin, "POST", "/api/users", map[string]any{"name": "U", "username": "linked", "password": goodPassword, "employee_id": live})
	want(t, r, 201)
	uid := r.Map(t)["id"].(string)
	wantErr(t, env.Do(t, testutil.Admin, "PUT", "/api/users/"+uid, map[string]any{"employee_id": 999999}), 400, "AUTH_USER_EMPLOYEE_NOT_FOUND")
	if n := env.QueryInt(t, `SELECT count(*) FROM users WHERE id = $1 AND employee_id = $2`, uid, live); n != 1 {
		t.Fatal("the refused update changed the link")
	}
}

// A calendar event's organizer and attendees must be employees that exist; a refused event is not stored at all (it
// used to be stored without the attendees after a 500). Adding an attendee needs an employee_id.
func TestCalendarEventPeopleMustExist(t *testing.T) {
	env := testutil.New(t)
	emp := env.Employee(t, "参会人")
	gone := env.Employee(t, "已删除")
	env.Exec(t, `UPDATE employees SET deleted_at = NOW() WHERE id = $1`, gone)
	event := func(organizer int, attendees ...int) map[string]any {
		return map[string]any{"title": "周会", "organizer_id": organizer, "attendee_ids": attendees,
			"start_time": "2026-01-01T09:00:00Z", "end_time": "2026-01-01T10:00:00Z"}
	}
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events", event(999999)), 400, "WECOM_EVENT_ORGANIZER_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events", event(gone)), 400, "WECOM_EVENT_ORGANIZER_NOT_FOUND")
	r := env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events", event(emp, emp, 999999))
	wantErr(t, r, 400, "WECOM_EVENT_ATTENDEE_NOT_FOUND")
	if d := errDetails(t, r); d["id"] != float64(999999) {
		t.Fatalf("details %v", d)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM calendar_events`); n != 0 {
		t.Fatalf("%d events stored by refused requests", n)
	}

	r = env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events", event(emp, emp))
	want(t, r, 201)
	id := idOf(r.Map(t))
	path := "/api/wecom/calendar/events/" + itoa(id) + "/attendees"
	wantErr(t, env.Do(t, testutil.Admin, "POST", path, map[string]any{}), 400, "REQUEST_FIELD_REQUIRED")
	wantErr(t, env.Do(t, testutil.Admin, "POST", path, map[string]any{"employee_id": 999999}), 400, "WECOM_EVENT_ATTENDEE_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "POST", path, map[string]any{"employee_id": gone}), 400, "WECOM_EVENT_ATTENDEE_NOT_FOUND")
	wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/calendar/events/999999/attendees", map[string]any{"employee_id": emp}), 404, "WECOM_EVENT_NOT_FOUND")
	if n := env.QueryInt(t, `SELECT count(*) FROM calendar_event_attendees WHERE event_id = $1`, id); n != 1 {
		t.Fatalf("%d attendees, want the one of the created event", n)
	}
}

// A notification needs someone to go to: without any recipient it is refused before anything is stored (the empty
// list used to break the NOT NULL column with a 500).
func TestNotificationWithoutRecipientsIsRefused(t *testing.T) {
	env := testutil.New(t)
	for _, body := range []map[string]any{
		{"content": "你好"},
		{"content": "你好", "to_userids": []string{}},
		{"content": "你好", "to_userids": []string{}, "to_partyids": []string{}, "to_tagids": []string{}},
	} {
		wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/wecom/notifications", body), 400, "WECOM_NOTIFICATION_NO_RECIPIENTS")
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM notifications`); n != 0 {
		t.Fatalf("%d notifications stored", n)
	}
}
