package recruitment

import "testing"

func TestApplyScoreFallback(t *testing.T) {
	cases := []struct {
		name        string
		basics      ResumeBasics
		score       ResumeScore
		wantName    string
		wantPhone   string
		wantEmail   string
	}{
		{
			name:     "regex has value, AI must not clobber",
			basics:   ResumeBasics{Name: "张三", Phone: "13900001111", Email: "a@b.com"},
			score:    ResumeScore{Name: "李四", Phone: "13800002222", Email: "fake@hallucinated.com"},
			wantName: "张三", wantPhone: "13900001111", wantEmail: "a@b.com",
		},
		{
			name:     "regex empty, AI fills validated name",
			basics:   ResumeBasics{},
			score:    ResumeScore{Name: "李博", Phone: "13965642449", Email: "553132973@qq.com"},
			wantName: "李博", wantPhone: "13965642449", wantEmail: "553132973@qq.com",
		},
		{
			name:     "AI fabricates phone, rejected by phoneRe",
			basics:   ResumeBasics{},
			score:    ResumeScore{Phone: "12345"},
			wantName: "", wantPhone: "", wantEmail: "",
		},
		{
			name:     "AI fabricates name (label), rejected by looksLikeName",
			basics:   ResumeBasics{},
			score:    ResumeScore{Name: "工作经历"},
			wantName: "", wantPhone: "", wantEmail: "",
		},
		{
			name:     "full-width phone normalized then accepted",
			basics:   ResumeBasics{},
			score:    ResumeScore{Phone: "１３９ ６５６４ ２４４９"},
			wantName: "", wantPhone: "13965642449", wantEmail: "",
		},
		{
			name:     "phone with +86 prefix stripped",
			basics:   ResumeBasics{},
			score:    ResumeScore{Phone: "+86 139 6564 2449"},
			wantName: "", wantPhone: "13965642449", wantEmail: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.basics
			applyScoreFallback(&b, &tc.score)
			if b.Name != tc.wantName || b.Phone != tc.wantPhone || b.Email != tc.wantEmail {
				t.Errorf("got name=%q phone=%q email=%q, want name=%q phone=%q email=%q",
					b.Name, b.Phone, b.Email, tc.wantName, tc.wantPhone, tc.wantEmail)
			}
		})
	}
}

func TestApplyProfileFallback(t *testing.T) {
	cases := []struct {
		name       string
		candName   string
		candPhone  string
		candEmail  *string
		basics     ResumeBasics
		score      ResumeScore
		wantName   string
		wantPhone  string
		wantEmailP *string
	}{
		{
			name: "garbage name repaired from AI",
			candName: "前端开发", candPhone: "13900001111",
			basics:  ResumeBasics{Name: "张三"},
			score:   ResumeScore{Name: "张三"},
			wantName: "张三", wantPhone: "13900001111",
		},
		{
			name: "real name never clobbered",
			candName: "孙磊", candPhone: "13900001111",
			basics:  ResumeBasics{Name: "李四"},
			score:   ResumeScore{Name: "李四"},
			wantName: "孙磊", wantPhone: "13900001111",
		},
		{
			name: "empty name filled from regex",
			candName: "", candPhone: "",
			basics:  ResumeBasics{Name: "郭亚杰", Phone: "13712345678"},
			score:   ResumeScore{},
			wantName: "郭亚杰", wantPhone: "13712345678",
		},
		{
			name: "empty email filled from AI",
			candName: "张三", candPhone: "13900001111",
			basics:  ResumeBasics{},
			score:   ResumeScore{Email: "z@qq.com"},
			wantName: "张三", wantPhone: "13900001111", wantEmailP: strPtr("z@qq.com"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Candidate{Name: tc.candName, Phone: tc.candPhone, Email: tc.candEmail}
			b := tc.basics
			applyProfileFallback(c, &b, &tc.score)
			if c.Name != tc.wantName || c.Phone != tc.wantPhone {
				t.Errorf("got name=%q phone=%q, want name=%q phone=%q", c.Name, c.Phone, tc.wantName, tc.wantPhone)
			}
			gotEmail := ""
			if c.Email != nil {
				gotEmail = *c.Email
			}
			wantEmail := ""
			if tc.wantEmailP != nil {
				wantEmail = *tc.wantEmailP
			}
			if gotEmail != wantEmail {
				t.Errorf("got email=%q, want email=%q", gotEmail, wantEmail)
			}
		})
	}
}
