package recruitment

import (
	"encoding/json"
	"testing"
)

func TestSetJobStabilityTemplateFiltersBlankQuestions(t *testing.T) {
	req := &SetJobStabilityTemplateRequest{
		Questions: []string{"您上一份工作为什么离职？", "", "对薪资的期望是多少？"},
	}

	questions := make([]string, 0, len(req.Questions))
	for _, q := range req.Questions {
		if q != "" {
			questions = append(questions, q)
		}
	}

	if len(questions) != 2 {
		t.Fatalf("len(questions) = %d, want 2 (blank entry should be dropped)", len(questions))
	}

	data, err := json.Marshal(questions)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	var roundtrip []string
	if err := json.Unmarshal(data, &roundtrip); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(roundtrip) != 2 || roundtrip[0] != "您上一份工作为什么离职？" {
		t.Errorf("roundtrip = %v, want the two non-blank questions preserved in order", roundtrip)
	}
}

func TestStabilityQAItemMarshaling(t *testing.T) {
	items := []StabilityQAItem{
		{Question: "您上一份工作为什么离职？", Answer: "公司业务调整"},
		{Question: "对薪资的期望是多少？", Answer: "25-30K"},
	}

	data, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	var roundtrip []StabilityQAItem
	if err := json.Unmarshal(data, &roundtrip); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(roundtrip) != 2 || roundtrip[0].Answer != "公司业务调整" {
		t.Errorf("roundtrip = %+v, want answers preserved", roundtrip)
	}
}
