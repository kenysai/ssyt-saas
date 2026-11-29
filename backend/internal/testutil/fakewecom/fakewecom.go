// Package fakewecom is a stand-in for the WeCom address-book API, for the E2E environment: scripts/test-backend.sh
// runs it as a program (cmd/fakewecom) and points the test backend's WECOM_API_BASE_URL at it, so no E2E test reaches
// a real WeCom. Reads answer a small directory; writes are applied to that directory and recorded, so a spec can see
// exactly what the backend sent and what the next preview then thinks.
//
// Control routes: POST /__fake/reset (back to the starting directory, no writes), GET /__fake/state.
package fakewecom

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"sync"
)

// Member is one member of the address book.
type Member struct {
	UserID         string `json:"userid"`
	Name           string `json:"name"`
	Alias          string `json:"alias,omitempty"`
	Department     []int  `json:"department"`
	MainDepartment int    `json:"main_department"`
	Position       string `json:"position,omitempty"`
	Mobile         string `json:"mobile,omitempty"`
	Telephone      string `json:"telephone,omitempty"`
	Email          string `json:"email,omitempty"`
	Gender         string `json:"gender,omitempty"` // "1" male, "2" female, as WeCom answers it
	Status         int    `json:"status"`           // 1 = activated
}

// Department is one department of the address book.
type Department struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID int    `json:"parentid"`
}

// Write is one member write the backend sent.
type Write struct {
	Path string         `json:"path"`
	Body map[string]any `json:"body"`
}

// State is everything a spec may want to look at.
type State struct {
	Departments []Department `json:"departments"`
	Members     []Member     `json:"members"`
	Writes      []Write      `json:"writes"`
}

// Fake is the directory. The zero value is not usable; build it with New.
type Fake struct {
	mu          sync.Mutex
	departments []Department
	members     map[string]Member
	writes      []Write
}

// New returns a directory with one department and one member, so that the outbound preview has something to compare
// with (an empty directory is refused by the backend on purpose).
func New() *Fake {
	f := &Fake{}
	f.reset()
	return f
}

func (f *Fake) reset() {
	f.departments = []Department{{ID: 1, Name: "E2E 公司", ParentID: 0}}
	f.members = map[string]Member{
		"wx-e2e": {UserID: "wx-e2e", Name: "企业微信成员", Department: []int{1}, MainDepartment: 1, Status: 1},
	}
	f.writes = nil
}

// Handler serves the WeCom endpoints the backend uses, plus the control routes.
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "access_token": "fake-wecom-token", "expires_in": 7200})
	})
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		departments := append([]Department(nil), f.departments...)
		f.mu.Unlock()
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "department": departments})
	})
	mux.HandleFunc("/user/list", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		members := make([]Member, 0, len(f.members))
		for _, m := range f.members {
			if containsInt(m.Department, queryInt(r, "department_id")) {
				members = append(members, m)
			}
		}
		f.mu.Unlock()
		sort.Slice(members, func(i, j int) bool { return members[i].UserID < members[j].UserID })
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "userlist": members})
	})
	mux.HandleFunc("/user/get", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		member, ok := f.members[r.URL.Query().Get("userid")]
		f.mu.Unlock()
		if !ok {
			writeJSON(w, map[string]any{"errcode": 60111, "errmsg": "user not found"})
			return
		}
		answer := map[string]any{"errcode": 0, "errmsg": "ok"}
		for k, v := range asMap(member) {
			answer[k] = v
		}
		writeJSON(w, answer)
	})
	mux.HandleFunc("/user/create", func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(r)
		if !ok {
			writeJSON(w, map[string]any{"errcode": 40058, "errmsg": "invalid body"})
			return
		}
		userID, _ := body["userid"].(string)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.writes = append(f.writes, Write{Path: "/user/create", Body: body})
		if _, exists := f.members[userID]; exists {
			writeJSON(w, map[string]any{"errcode": 60004, "errmsg": "userid existed"})
			return
		}
		f.members[userID] = memberFrom(userID, body)
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok"})
	})
	mux.HandleFunc("/user/update", func(w http.ResponseWriter, r *http.Request) {
		body, ok := readBody(r)
		if !ok {
			writeJSON(w, map[string]any{"errcode": 40058, "errmsg": "invalid body"})
			return
		}
		userID, _ := body["userid"].(string)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.writes = append(f.writes, Write{Path: "/user/update", Body: body})
		member, exists := f.members[userID]
		if !exists {
			writeJSON(w, map[string]any{"errcode": 60111, "errmsg": "user not found"})
			return
		}
		f.members[userID] = mergeMember(member, body)
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok"})
	})
	mux.HandleFunc("/__fake/reset", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reset()
		f.mu.Unlock()
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/__fake/state", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		state := State{Departments: append([]Department(nil), f.departments...), Writes: append([]Write(nil), f.writes...)}
		for _, m := range f.members {
			state.Members = append(state.Members, m)
		}
		f.mu.Unlock()
		sort.Slice(state.Members, func(i, j int) bool { return state.Members[i].UserID < state.Members[j].UserID })
		if state.Writes == nil {
			state.Writes = []Write{}
		}
		writeJSON(w, state)
	})
	return mux
}

// memberFrom builds a member from a /user/create body; mergeMember applies an update to one.
func memberFrom(userID string, body map[string]any) Member {
	return mergeMember(Member{UserID: userID, MainDepartment: 1, Status: 1}, body)
}

// mergeMember applies the fields an update carries, leaving the rest as they were (that is what WeCom does).
func mergeMember(m Member, body map[string]any) Member {
	m.UserID = str(body["userid"], m.UserID)
	m.Name = str(body["name"], m.Name)
	m.Alias = str(body["alias"], m.Alias)
	m.Mobile = str(body["mobile"], m.Mobile)
	m.Telephone = str(body["telephone"], m.Telephone)
	m.Email = str(body["email"], m.Email)
	m.Position = str(body["position"], m.Position)
	if g, ok := body["gender"]; ok {
		m.Gender = numberString(g)
	}
	if depts := ints(body["department"]); len(depts) > 0 {
		m.Department = depts
	}
	if main := numberString(body["main_department"]); main != "" && main != "0" {
		m.MainDepartment = int(number(main))
	}
	return m
}

// asMap renders a member as the object /user/get answers with.
func asMap(m Member) map[string]any {
	return map[string]any{
		"userid": m.UserID, "name": m.Name, "alias": m.Alias, "department": m.Department,
		"main_department": m.MainDepartment, "position": m.Position, "mobile": m.Mobile,
		"telephone": m.Telephone, "email": m.Email, "gender": m.Gender, "status": m.Status,
	}
}

func readBody(r *http.Request) (map[string]any, bool) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, false
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, false
	}
	return body, true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func queryInt(r *http.Request, key string) int {
	return int(number(r.URL.Query().Get(key)))
}

func number(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func numberString(v any) string {
	switch x := v.(type) {
	case float64:
		return itoa(int(x))
	case string:
		return x
	}
	return ""
}

func itoa(n int) string { return strconv.Itoa(n) }

func ints(v any) []int {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(raw))
	for _, item := range raw {
		if f, ok := item.(float64); ok {
			out = append(out, int(f))
		}
	}
	return out
}

func str(v any, fallback string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fallback
}

func containsInt(list []int, want int) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
