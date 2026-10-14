package recruit

import (
	"encoding/json"
	"testing"
)

func TestOptTellsAbsentFromNull(t *testing.T) {
	var req UpdateCandidateRequest
	if err := json.Unmarshal([]byte(`{"email": null, "age": 30, "current_status": "已入职"}`), &req); err != nil {
		t.Fatal(err)
	}
	if !req.Email.Set || req.Email.Value != nil {
		t.Errorf("null clears: %+v", req.Email)
	}
	if !req.Age.Set || req.Age.Value == nil || *req.Age.Value != 30 {
		t.Errorf("value: %+v", req.Age)
	}
	if req.Name.Set || req.Phone.Set {
		t.Error("absent fields must stay unset")
	}
	if err := json.Unmarshal([]byte(`{"age": "x"}`), &req); err == nil {
		t.Error("a wrong type is an error")
	}
}
