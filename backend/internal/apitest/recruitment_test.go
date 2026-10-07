//go:build integration

package apitest

import (
	"bytes"
	"context"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestJobCreateAndStatusTransitions(t *testing.T) {
	env := testutil.New(t)
	dept := env.Department(t, "HR-Dept", 0)

	want(t, env.Do(t, testutil.Admin, "POST", "/api/jobs", map[string]any{"employment_type": "full_time"}), 400) // title required
	r := env.Do(t, testutil.Admin, "POST", "/api/jobs", map[string]any{"title": "Go Dev", "employment_type": "full_time", "department_id": dept, "headcount": 2})
	want(t, r, 201)
	id := idOf(r.Map(t))
	if env.QueryInt(t, `SELECT department_id FROM jobs WHERE id=$1`, id) != dept {
		t.Fatal("department not stored")
	}

	status := func() (s string, posted, closed bool) {
		_ = env.Pool.QueryRow(context.Background(), `SELECT status, posted_at IS NOT NULL, closed_at IS NOT NULL FROM jobs WHERE id=$1`, id).Scan(&s, &posted, &closed)
		return
	}
	if s, _, _ := status(); s != "draft" {
		t.Fatalf("new job should be draft, got %s", s)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/jobs/"+itoa(id)+"/status", map[string]any{"status": "open"}), 200)
	if s, posted, _ := status(); s != "open" {
		t.Fatalf("open: status=%s", s)
	} else if !posted {
		t.Fatal("posted_at not persisted when a job is opened")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/jobs/"+itoa(id)+"/status", map[string]any{"status": "closed"}), 200)
	if s, _, closed := status(); s != "closed" {
		t.Fatalf("closed: status=%s", s)
	} else if !closed {
		t.Fatal("closed_at not persisted when a job is closed")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/jobs/"+itoa(id)+"/status", map[string]any{"status": "open"}), 200)
	if _, posted, closed := status(); !posted || closed {
		t.Fatalf("reopen: posted=%v closed=%v (want true,false)", posted, closed)
	}
	g := env.Do(t, testutil.Admin, "GET", "/api/jobs/"+itoa(id), nil)
	want(t, g, 200)
	if m, _ := g.Map(t)["data"].(map[string]any); m != nil && m["posted_at"] == nil {
		t.Fatal("GET job should return posted_at")
	}
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/jobs/"+itoa(id)+"/status", map[string]any{}), 400)
	want(t, env.Do(t, testutil.Admin, "PUT", "/api/jobs/99999/status", map[string]any{"status": "open"}), 404)
	want(t, env.Do(t, testutil.Admin, "GET", "/api/jobs/99999", nil), 404)
}

func TestJobListPagination(t *testing.T) {
	env := testutil.New(t)
	for _, title := range []string{"J1", "J2", "J3"} {
		want(t, env.Do(t, testutil.Admin, "POST", "/api/jobs", map[string]any{"title": title, "employment_type": "full_time"}), 201)
	}
	p := listPage(t, env.Do(t, testutil.Admin, "GET", "/api/jobs?page=1&page_size=2", nil))
	if len(p.Items) != 2 || p.Total != 3 || p.PageSize != 2 {
		t.Fatalf("page1: %+v", p)
	}
	p = listPage(t, env.Do(t, testutil.Admin, "GET", "/api/jobs?page=2&page_size=2", nil))
	if len(p.Items) != 1 || p.Page != 2 {
		t.Fatalf("page2: %+v", p)
	}
	// page_size is clamped to the maximum; page < 1 and page_size < 1 fall back to defaults
	p = listPage(t, env.Do(t, testutil.Admin, "GET", "/api/jobs?page_size=100000", nil))
	if p.PageSize != 1000 {
		t.Fatalf("page_size not clamped: %d", p.PageSize)
	}
	p = listPage(t, env.Do(t, testutil.Admin, "GET", "/api/jobs?page=0&page_size=-5", nil))
	if p.Page != 1 || p.PageSize != 20 {
		t.Fatalf("defaults: page=%d size=%d", p.Page, p.PageSize)
	}
}

func TestResumeUploadLimits(t *testing.T) {
	env := testutil.New(t)
	const path = "/api/candidates/analyze"

	// not multipart -> 400
	want(t, env.Do(t, testutil.Admin, "POST", path, map[string]any{"x": 1}), 400)

	// multipart without the file part -> 400
	ct, body := multipartFile(t, "other", "a.txt", []byte("x"), nil)
	want(t, env.DoRaw(t, testutil.Admin, "POST", path, ct, body), 400)

	// body above the 20MB (+1MB overhead) cap -> 413
	big := bytes.Repeat([]byte("a"), 22<<20)
	ct, body = multipartFile(t, "file", "resume.txt", big, nil)
	want(t, env.DoRaw(t, testutil.Admin, "POST", path, ct, body), 413)

	// attachments and upload-create share the cap
	ct, body = multipartFile(t, "file", "resume.pdf", big, map[string]string{"source": "website"})
	want(t, env.DoRaw(t, testutil.Admin, "POST", "/api/candidates/upload-create", ct, body), 413)

	// unsupported extension is rejected during extraction (4xx, never 2xx/5xx)
	ct, body = multipartFile(t, "file", "malware.exe", []byte("MZ\x90\x00"), nil)
	r := env.DoRaw(t, testutil.Admin, "POST", path, ct, body)
	if r.Status < 400 || r.Status >= 500 {
		t.Fatalf("unsupported extension: want 4xx, got %s", r)
	}

	// permission still enforced before parsing
	ct, body = multipartFile(t, "file", "a.txt", []byte("x"), nil)
	want(t, env.DoRaw(t, testutil.User("t-none"), "POST", path, ct, body), 403)
}

func TestOfferSelfServiceAcceptIsAtomicAndIdempotent(t *testing.T) {
	env := testutil.New(t)
	ctx := context.Background()
	job := env.QueryInt(t, `INSERT INTO jobs (title, employment_type, status, headcount) VALUES ('J','full_time','open',3) RETURNING id`)
	cand := env.QueryInt(t, `INSERT INTO candidates (name, phone, source, status) VALUES ('Cand','13812345678','website','offer') RETURNING id`)
	app := env.QueryInt(t, `INSERT INTO applications (candidate_id, job_id, status) VALUES ($1,$2,'offer') RETURNING id`, cand, job)
	offer := env.QueryInt(t, `INSERT INTO offers (application_id, status, position_title, salary, offer_token, offer_token_expiry)
		VALUES ($1,'sent','Dev',20000,'tok-accept', NOW() + interval '7 days') RETURNING id`, app)

	url := "/api/public/offer-link/tok-accept/accept"
	// wrong phone digits -> 401 and nothing changes
	want(t, env.Do(t, testutil.Anonymous, "POST", url, map[string]any{"phone4": "0000", "signature_data": "sig"}), 401)
	var st string
	_ = env.Pool.QueryRow(ctx, `SELECT status FROM offers WHERE id=$1`, offer).Scan(&st)
	if st != "sent" {
		t.Fatalf("offer status changed by wrong-phone attempt: %s", st)
	}

	body := map[string]any{"phone4": "1234", "signature_data": "data:image/png;base64,AAA"}
	want(t, env.Do(t, testutil.Anonymous, "POST", url, body), 200)
	// second accept -> 409, no duplicate side effects
	want(t, env.Do(t, testutil.Anonymous, "POST", url, body), 409)

	_ = env.Pool.QueryRow(ctx, `SELECT status FROM offers WHERE id=$1`, offer).Scan(&st)
	if st != "accepted" {
		t.Fatalf("offer status = %s", st)
	}
	if n := env.QueryInt(t, `SELECT filled_count FROM jobs WHERE id=$1`, job); n != 1 {
		t.Fatalf("filled_count must be incremented exactly once, got %d", n)
	}
	var cs, as string
	_ = env.Pool.QueryRow(ctx, `SELECT status FROM candidates WHERE id=$1`, cand).Scan(&cs)
	_ = env.Pool.QueryRow(ctx, `SELECT status FROM applications WHERE id=$1`, app).Scan(&as)
	if cs != "hired" || as != "hired" {
		t.Fatalf("candidate/application status = %s/%s, want hired/hired", cs, as)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM candidate_track_logs WHERE candidate_id=$1 AND action='offer_accepted_self_service'`, cand); n != 1 {
		t.Fatalf("want exactly 1 track log, got %d", n)
	}
	// declining after acceptance is also refused
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/public/offer-link/tok-accept/decline", map[string]any{"phone4": "1234"}), 409)
	want(t, env.Do(t, testutil.Anonymous, "POST", "/api/public/offer-link/unknown/accept", body), 404)
}
