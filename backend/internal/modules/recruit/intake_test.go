package recruit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"go.uber.org/zap"
)

func TestResolvePhone(t *testing.T) {
	for _, tc := range []struct{ ai, text, want string }{
		{"138-0000-0001", "", "13800000001"},                   // the model's number, normalised
		{"+86 138 0000 0002", "联系 13900000000", "13800000002"}, // the model wins over the text
		{"", "手机：139-0000-0003", "13900000003"},                // the model found none: the text
		{"无", "电话 +8613700000004", "13700000004"},              // the model wrote a word: the text
		{"", "没有号码", PlaceholderPhone},                         // nowhere: the placeholder
		{"未识别", "", PlaceholderPhone},                          // the model echoed the placeholder
		{"", "订单号 138000000012345", PlaceholderPhone},          // a piece of a longer number is not a phone
	} {
		if got := resolvePhone(tc.ai, tc.text); got != tc.want {
			t.Errorf("resolvePhone(%q, %q) = %q, want %q", tc.ai, tc.text, got, tc.want)
		}
	}
}

func TestIntakeFieldsFromTheCleaningResult(t *testing.T) {
	c := CleanResult{CleanedText: "全文", Basics: Basics{Name: "张三", Email: "a@b.cn", BaseCity: "上海", YearsOfExperience: 5, Age: 0, ExpectedSalary: "30K", Source: "猎聘"}}
	n := intakeFields(c, "张三简历.pdf", "")
	if n.Name != "张三" || *n.Email != "a@b.cn" || n.BaseCity != "上海" || *n.Years != 5 || n.Age != nil || n.ExpectedSalary != "30K" || n.Source != "猎聘" || n.ResumeText != "全文" {
		t.Errorf("%+v", n)
	}
	if n := intakeFields(c, "x.pdf", "内推"); n.Source != "内推" {
		t.Errorf("the uploader's channel wins over the model's: %q", n.Source)
	}
	empty := intakeFields(CleanResult{CleanedText: "x"}, "李四的简历.docx", "")
	if empty.Name != "李四的简历" || empty.BaseCity != "未知" || empty.Source != "BOSS直聘" || empty.Email != nil || empty.Years != nil {
		t.Errorf("rims' defaults for what is missing: %+v", empty)
	}
	long := intakeFields(CleanResult{}, strings.Repeat("长", 100)+".pdf", "")
	if textRunes(long.Name) != 64 {
		t.Errorf("a file name used as the name is cut to the column: %d", textRunes(long.Name))
	}
}

func TestPhoneTakenEventShowsTheHolderOnlyInScope(t *testing.T) {
	reason := "预算冻结"
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	h := &IntakeHolder{ID: 7, Name: "李四", Scope: ScopePool, ReserveReason: &reason, ReservedAt: &at, InScope: true}
	e := phoneTakenEvent("13800000001", h, []ArchiveRecord{})
	if e["existing_candidate_id"] != 7 || e["existing_name"] != "李四" || e["existing_scope"] != ScopePool || e["existing_reserve_reason"] != &reason || e["code"] != "RECRUIT_PHONE_TAKEN" {
		t.Errorf("in scope: %v", e)
	}
	h.InScope = false
	e = phoneTakenEvent("13800000001", h, []ArchiveRecord{})
	for _, k := range []string{"existing_candidate_id", "existing_name", "existing_scope", "existing_reserve_reason", "existing_reserved_at"} {
		if v, present := e[k]; !present || v != nil {
			t.Errorf("%s must be present and null out of scope: %v", k, v)
		}
	}
	if b, _ := json.Marshal(e); strings.Contains(string(b), "李四") || strings.Contains(string(b), "预算冻结") {
		t.Errorf("nothing about the holder leaks: %s", b)
	}
}

func TestEveryStreamCodeHasAMessage(t *testing.T) {
	for _, code := range []string{sseCodeTextTooShort, sseCodeUnreadable, sseCodeDocConversion, sseCodeAINotConfig, sseCodeAICleanFailed, sseCodeAIFailed,
		sseCodeAIEmpty, sseCodeSaveFailed, sseCodeJobNotFound, sseCodeNotFound, sseCodeInProgress} {
		if strings.TrimSpace(sseMessage(code)) == "" {
			t.Errorf("%s has no fallback message", code)
		}
		if e := errEvent(code); e["stage"] != "error" || e["code"] != code || e["msg"] == "" {
			t.Errorf("errEvent(%s) = %v", code, e)
		}
	}
	// the two the stream wording is tied to rims' text
	if !strings.Contains(sseMessage(sseCodeTextTooShort), "抽出文本过短（< 40 字）") {
		t.Errorf("rims' wording: %q", sseMessage(sseCodeTextTooShort))
	}
}

func TestFailureCodes(t *testing.T) {
	for err, want := range map[error]string{
		aiclient.ErrNotConfigured:          "RECRUIT_AI_NOT_CONFIGURED",
		ErrAIEmpty:                         "RECRUIT_AI_EMPTY",
		ErrResumeTooShort:                  "RECRUIT_RESUME_TEXT_TOO_SHORT",
		aiclient.ErrTimeout:                "RECRUIT_AI_FAILED",
		aiclient.ErrNetwork:                "RECRUIT_AI_FAILED",
		&aiclient.StatusError{Status: 429}: "RECRUIT_AI_FAILED",
	} {
		if got := failureCode(err); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !cancelled(ctx, nil) || !cancelled(context.Background(), aiclient.ErrCanceled) || cancelled(context.Background(), aiclient.ErrTimeout) {
		t.Error("only a stop from outside is a cancellation: a timeout is a failure")
	}
}

func TestTopResultsBestFirstEarlierOnATie(t *testing.T) {
	in := []BatchResult{{Name: "a", Score: 60}, {Name: "b", Score: 80}, {Name: "c", Score: 60}, {Name: "d", Score: 90}, {Name: "e", Score: 80}, {Name: "f", Score: 10}}
	got := topResults(in, 5)
	names := ""
	for _, r := range got {
		names += r.Name
	}
	if names != "dbeac" {
		t.Errorf("top five: %s", names)
	}
	if in[0].Name != "a" {
		t.Error("the input is not reordered")
	}
	if got := topResults(nil, 5); got == nil || len(got) != 0 {
		t.Error("no results is an empty list, not null")
	}
}

func TestBatchLogLines(t *testing.T) {
	l := blog(logWarn, "file.duplicate", "phone", "1380", "id", 5)
	if l.Level != "warn" || l.Key != "file.duplicate" || l.Params["id"] != 5 || l.At.Location() != time.UTC || time.Since(l.At) > time.Minute {
		t.Errorf("%+v", l)
	}
	b, _ := json.Marshal(blog(logInfo, "batch.finished"))
	if strings.Contains(string(b), "params") {
		t.Errorf("no params, none shown: %s", b)
	}
	if string(logsJSON(nil)) != "[]" || string(logsJSON([]BatchLog{})) != "[]" || !strings.HasPrefix(string(logsJSON([]BatchLog{l})), "[{") {
		t.Error("an empty log is [] (a JSON null would be appended as an entry)")
	}
	id1, _ := newTaskID()
	id2, _ := newTaskID()
	if len(id1) != 32 || id1 == id2 || strings.Trim(id1, "0123456789abcdef") != "" {
		t.Errorf("task ids are 32 random hex characters: %q %q", id1, id2)
	}
}

func TestScopeSnapshotRoundTrip(t *testing.T) {
	in := datascope.Owner{Mode: datascope.OwnerDepartment, UserID: "u1", DeptIDs: []int{3, 4}}
	var snap scopeSnapshot
	if err := json.Unmarshal(mustJSON(scopeSnapshot{Mode: in.Mode, UserID: in.UserID, DeptIDs: in.DeptIDs}), &snap); err != nil {
		t.Fatal(err)
	}
	if got := snap.owner(); got.Mode != in.Mode || got.UserID != "u1" || len(got.DeptIDs) != 2 {
		t.Errorf("%+v", got)
	}
}

func TestMobileAndExtensionHelpers(t *testing.T) {
	for p, want := range map[string]bool{"13800000000": true, "19912345678": true, "12800000000": false, "1380000000": false, "138000000000": false, "1380000000a": false, "": false} {
		if isMobile(p) != want {
			t.Errorf("isMobile(%q) = %v", p, !want)
		}
	}
	for k, want := range map[resumetext.Kind]string{resumetext.KindPDF: ".pdf", resumetext.KindDOCX: ".docx", resumetext.KindDOC: ".doc", resumetext.KindTXT: ".txt",
		resumetext.KindPNG: ".png", resumetext.KindJPEG: ".jpg", resumetext.KindWEBP: ".webp"} {
		if got := kindExtension(k); got != want {
			t.Errorf("%s: %q", k, got)
		}
	}
	if checkPoolFields(strings.Repeat("因", 65), "") == nil || checkPoolFields("", strings.Repeat("向", 33)) == nil || checkPoolFields(strings.Repeat("因", 64), strings.Repeat("向", 32)) != nil {
		t.Error("the pool fields are held to 64 and 32 characters")
	}
	if e := detectErr(t, "x.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"), false); e == nil {
		t.Error("a picture is refused while vision is off")
	}
	if e := detectErr(t, "x.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"), true); e != nil {
		t.Errorf("and taken when it is on: %v", e)
	}
}

func detectErr(t *testing.T, name string, data []byte, vision bool) error {
	t.Helper()
	_, err := detectFile(name, data, vision)
	return err
}

// ---------------------------------------------------------------- reading a file, with the vision path

// fixture reads a golden sample of the text extraction.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "pkg", "resumetext", "testdata", "golden", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakePdftoppm is a stand-in for the page renderer: it writes one tiny "JPEG" per call.
func fakePdftoppm(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pdftoppm")
	script := "#!/bin/sh\ncat >/dev/null\nprintf '\\377\\330\\377\\340fake-page' > page-1.jpg\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// visionIntake is an intake whose environment model is "env-model"; visionModel is the setting ("" = not set).
func visionIntake(t *testing.T, visionModel string, ext *resumetext.Extractor) (*Intake, *fakeai.Server) {
	t.Helper()
	return visionIntakeEnv(t, visionModel, "env-model", ext)
}

// visionIntakeEnv also names the environment's AI_MODEL, which the vision path uses when the setting is empty.
func visionIntakeEnv(t *testing.T, visionModel, envModel string, ext *resumetext.Extractor) (*Intake, *fakeai.Server) {
	t.Helper()
	fake := fakeai.Start()
	t.Cleanup(fake.Close)
	rows := map[string]string{}
	if visionModel != "" {
		rows[SettingVisionModel] = visionModel
	}
	store := &SettingsStore{load: func(context.Context) (map[string]string, error) { return rows, nil }}
	ai := NewAI(aiclient.New("k", fake.URL, envModel, 5*time.Second, zap.NewNop()), store, envModel, nil, zap.NewNop())
	return &Intake{ai: ai, extract: ext, log: zap.NewNop()}, fake
}

func TestReadResumeSendsAScanToTheVisionModel(t *testing.T) {
	scan := fixture(t, "scanned-image-only.pdf")
	in, fake := visionIntake(t, "vision-x", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t), Timeout: 10 * time.Second})
	var events []string
	text, code := in.readResume(context.Background(), resumetext.KindPDF, scan, func(e Event) { events = append(events, e["stage"].(string)) })
	if code != "" || text != fakeai.VisionText {
		t.Fatalf("code %q text %q", code, text)
	}
	if strings.Join(events, ",") != "vision" {
		t.Errorf("the screen is told the vision model is reading: %v", events)
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Kind != fakeai.KindVision || calls[0].Model != "vision-x" || calls[0].Images != 1 {
		t.Errorf("calls: %+v", calls)
	}
}

func TestReadResumeWithoutVisionRefusesAScan(t *testing.T) {
	scan := fixture(t, "scanned-image-only.pdf")
	for name, tc := range map[string]struct {
		model    string
		envModel string // AI_MODEL, what an empty vision setting falls back to
		ext      *resumetext.Extractor
		setup    func(f *fakeai.Server)
	}{
		// the path is off only when there is no model at all: neither the setting nor the environment's
		"vision off":        {"", "", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t), Timeout: 10 * time.Second}, nil},
		"no renderer":       {"vision-x", "env-model", &resumetext.Extractor{Timeout: 10 * time.Second}, nil},
		"vision call fails": {"vision-x", "env-model", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t), Timeout: 10 * time.Second}, func(f *fakeai.Server) { f.SetMode(fakeai.KindVision, fakeai.ModeError, 0) }},
		"not resume text": {"vision-x", "env-model", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t), Timeout: 10 * time.Second}, func(f *fakeai.Server) {
			f.Script(func(r fakeai.Request) *fakeai.Reply {
				if r.Kind == fakeai.KindVision {
					return &fakeai.Reply{Content: "无法识别"}
				}
				return nil
			})
		}},
	} {
		in, fake := visionIntakeEnv(t, tc.model, tc.envModel, tc.ext)
		if tc.setup != nil {
			tc.setup(fake)
		}
		text, code := in.readResume(context.Background(), resumetext.KindPDF, scan, func(Event) {})
		if text != "" || code != "RECRUIT_RESUME_UNREADABLE" {
			t.Errorf("%s: text %q code %q", name, text, code)
		}
		if tc.model == "" && tc.envModel == "" && len(fake.Calls()) != 0 {
			t.Errorf("%s: with the path off, nothing leaves for the provider", name)
		}
	}
}

func TestReadResumeOfAPictureNeedsTheVisionModel(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")
	in, fake := visionIntakeEnv(t, "", "", &resumetext.Extractor{}) // no vision model and no AI_MODEL: off
	if text, code := in.readResume(context.Background(), resumetext.KindPNG, png, func(Event) {}); text != "" || code != "RECRUIT_RESUME_UNREADABLE" || len(fake.Calls()) != 0 {
		t.Errorf("off: %q %q", text, code)
	}
	in, fake = visionIntake(t, "vision-x", &resumetext.Extractor{})
	text, code := in.readResume(context.Background(), resumetext.KindPNG, png, func(Event) {})
	if code != "" || text != fakeai.VisionText || len(fake.Calls()) != 1 || fake.Calls()[0].Images != 1 {
		t.Errorf("on: %q %q %+v", text, code, fake.Calls())
	}
}

// An empty vision setting is no longer "off": the environment's AI_MODEL reads the pictures and the scans.
func TestReadResumeUsesTheEnvironmentModelWhenTheVisionSettingIsEmpty(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")
	in, fake := visionIntake(t, "", &resumetext.Extractor{})
	if got := in.visionModel(context.Background()); got != "env-model" {
		t.Fatalf("the effective vision model: %q", got)
	}
	text, code := in.readResume(context.Background(), resumetext.KindPNG, png, func(Event) {})
	if code != "" || text != fakeai.VisionText || len(fake.Calls()) != 1 || fake.Calls()[0].Model != "env-model" {
		t.Errorf("picture: %q %q %+v", text, code, fake.Calls())
	}
	scan := fixture(t, "scanned-image-only.pdf")
	in, fake = visionIntake(t, "", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t), Timeout: 10 * time.Second})
	text, code = in.readResume(context.Background(), resumetext.KindPDF, scan, func(Event) {})
	if code != "" || text != fakeai.VisionText || len(fake.Calls()) != 1 || fake.Calls()[0].Model != "env-model" {
		t.Errorf("scan: %q %q %+v", text, code, fake.Calls())
	}
	// a model set in the settings still wins over the environment's
	in, _ = visionIntake(t, "vision-x", &resumetext.Extractor{})
	if got := in.visionModel(context.Background()); got != "vision-x" {
		t.Errorf("the setting wins: %q", got)
	}
	// and with no AI configured at all the path is off whatever the names
	in, _ = visionIntake(t, "vision-x", &resumetext.Extractor{})
	in.ai.client = aiclient.New("", "http://unused", "env-model", time.Second, zap.NewNop())
	if got := in.visionModel(context.Background()); got != "" {
		t.Errorf("no API key: %q", got)
	}
}

func TestReadResumeDoesNotCallTheVisionModelForReadableText(t *testing.T) {
	in, fake := visionIntake(t, "vision-x", &resumetext.Extractor{Pdftoppm: fakePdftoppm(t)})
	body := []byte(strings.Repeat("姓名：张三 手机：13800000000 工作经历：示例科技有限公司 后端工程师 负责订单系统。\n", 3))
	text, code := in.readResume(context.Background(), resumetext.KindTXT, body, func(Event) {})
	if code != "" || !strings.Contains(text, "张三") || len(fake.Calls()) != 0 {
		t.Errorf("%q %q %v", text, code, fake.Calls())
	}
	// a text that is only short is returned as it is (the caller says "too short"): a text file has no pictures
	short, code := in.readResume(context.Background(), resumetext.KindTXT, []byte("太短"), func(Event) {})
	if code != "" || short != "太短" || len(fake.Calls()) != 0 {
		t.Errorf("short: %q %q", short, code)
	}
}
