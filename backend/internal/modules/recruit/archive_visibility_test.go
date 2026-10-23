package recruit

import (
	"encoding/json"
	"testing"
)

func TestPickPublic(t *testing.T) {
	row := json.RawMessage(`{"日期":"2023-01-01","岗位":"Java","面试评价":"一般","备注":"x"}`)
	cases := []struct {
		name   string
		data   string
		public []string
		want   string
		hidden int
	}{
		{"some columns", string(row), []string{"岗位", "日期"}, `{"岗位":"Java","日期":"2023-01-01"}`, 2},
		{"none public", string(row), nil, `{}`, 4},
		{"empty list", string(row), []string{}, `{}`, 4},
		{"all public", string(row), []string{"日期", "岗位", "面试评价", "备注"}, `{"备注":"x","岗位":"Java","日期":"2023-01-01","面试评价":"一般"}`, 0},
		{"a public column the row does not have", string(row), []string{"岗位", "没有的列"}, `{"岗位":"Java"}`, 3},
		{"an empty row", `{}`, []string{"岗位"}, `{}`, 0},
		{"data is not an object", `["a","b"]`, []string{"岗位"}, `{}`, 0},
		{"data is a string", `"面试评价"`, []string{"岗位"}, `{}`, 0},
		{"data is null", `null`, []string{"岗位"}, `{}`, 0},
		{"data is broken", `{"岗位":`, []string{"岗位"}, `{}`, 0},
		{"data is empty", ``, []string{"岗位"}, `{}`, 0},
	}
	for _, c := range cases {
		got, hidden := pickPublic(json.RawMessage(c.data), c.public)
		var g, w map[string]any
		if err := json.Unmarshal(got, &g); err != nil {
			t.Errorf("%s: %q is not JSON: %v", c.name, got, err)
			continue
		}
		_ = json.Unmarshal([]byte(c.want), &w)
		if len(g) != len(w) || hidden != c.hidden {
			t.Errorf("%s: got %s hidden %d, want %s hidden %d", c.name, got, hidden, c.want, c.hidden)
			continue
		}
		for k, v := range w {
			if g[k] != v {
				t.Errorf("%s: %s = %v, want %v", c.name, k, g[k], v)
			}
		}
	}
}

// What is hidden never appears in the output, whatever the column is called.
func TestPickPublicNeverLeaksAHiddenValue(t *testing.T) {
	got, _ := pickPublic(json.RawMessage(`{"岗位":"Java","面试评价":"很敏感","a\"b":"也敏感"}`), []string{"岗位"})
	if s := string(got); s != `{"岗位":"Java"}` {
		t.Errorf("%s", s)
	}
}
