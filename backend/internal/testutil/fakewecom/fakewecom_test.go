package fakewecom

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// call sends one request to the fake and decodes the answer.
func call(t *testing.T, srv *httptest.Server, method, path, body string) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return out
}

func state(t *testing.T, srv *httptest.Server) State {
	t.Helper()
	raw := call(t, srv, http.MethodGet, "/__fake/state", "")
	b, _ := json.Marshal(raw)
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestReadsAnswerTheStartingDirectory(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()

	depts := call(t, srv, http.MethodGet, "/department/list", "")
	if got := depts["department"].([]any); len(got) != 1 {
		t.Fatalf("departments = %v", depts)
	}
	users := call(t, srv, http.MethodGet, "/user/list?department_id=1", "")
	if got := users["userlist"].([]any); len(got) != 1 {
		t.Fatalf("members = %v", users)
	}
	if code := call(t, srv, http.MethodGet, "/user/get?userid=nobody", "")["errcode"]; code != float64(60111) {
		t.Errorf("unknown member: errcode = %v, want 60111", code)
	}
}

func TestCreateAddsTheMemberAndRecordsTheWrite(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()

	answer := call(t, srv, http.MethodPost, "/user/create",
		`{"userid":"SS001","name":"张三","department":[1],"main_department":1,"mobile":"13800000000"}`)
	if answer["errcode"] != float64(0) {
		t.Fatalf("create = %v", answer)
	}
	st := state(t, srv)
	if len(st.Writes) != 1 || st.Writes[0].Path != "/user/create" || st.Writes[0].Body["userid"] != "SS001" {
		t.Fatalf("writes = %+v", st.Writes)
	}
	var created *Member
	for i := range st.Members {
		if st.Members[i].UserID == "SS001" {
			created = &st.Members[i]
		}
	}
	if created == nil || created.Name != "张三" || created.Mobile != "13800000000" || created.MainDepartment != 1 {
		t.Fatalf("created member = %+v", created)
	}
	// the next preview must see the member it just created
	again := call(t, srv, http.MethodPost, "/user/create", `{"userid":"SS001","name":"张三","department":[1]}`)
	if again["errcode"] != float64(60004) {
		t.Errorf("duplicate create: errcode = %v, want 60004", again["errcode"])
	}
}

func TestUpdateMergesAndUnknownMemberIs60111(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()

	if code := call(t, srv, http.MethodPost, "/user/update", `{"userid":"nobody","name":"X"}`)["errcode"]; code != float64(60111) {
		t.Errorf("unknown update: errcode = %v, want 60111", code)
	}
	if code := call(t, srv, http.MethodPost, "/user/update", `{"userid":"wx-e2e","name":"改名","department":[1]}`)["errcode"]; code != float64(0) {
		t.Fatalf("update: errcode = %v", code)
	}
	got := call(t, srv, http.MethodGet, "/user/get?userid=wx-e2e", "")
	if got["name"] != "改名" {
		t.Errorf("member name = %v, want the updated one", got["name"])
	}
}

func TestResetForgetsWritesAndTheCreatedMembers(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()

	call(t, srv, http.MethodPost, "/user/create", `{"userid":"SS002","name":"李四","department":[1]}`)
	call(t, srv, http.MethodPost, "/__fake/reset", "")
	st := state(t, srv)
	if len(st.Writes) != 0 {
		t.Errorf("writes after reset = %+v", st.Writes)
	}
	if len(st.Members) != 1 || st.Members[0].UserID != "wx-e2e" {
		t.Errorf("members after reset = %+v", st.Members)
	}
}
