//go:build integration

package apitest

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

type settingsView struct {
	Values       map[string]string `json:"values"`
	Defaults     map[string]string `json:"defaults"`
	Overridden   []string          `json:"overridden"`
	EnvModel     string            `json:"env_model"`
	AIConfigured bool              `json:"ai_configured"`
}

func getSettings(t *testing.T, env *testutil.Env, who testutil.Identity) settingsView {
	t.Helper()
	r := env.Do(t, who, "GET", "/api/recruit/settings", nil)
	want(t, r, 200)
	var v settingsView
	r.Decode(t, &v)
	return v
}

func putSetting(env *testutil.Env, t *testing.T, who testutil.Identity, key, value string) *testutil.Resp {
	t.Helper()
	return env.Do(t, who, "PUT", "/api/recruit/settings/"+key, map[string]any{"value": value})
}

var settingKeys = []string{"ai_clean_model", "ai_clean_temperature", "ai_clean_max_tokens", "ai_analyze_model", "ai_analyze_master_temperature",
	"ai_analyze_master_max_tokens", "prompt_clean_master", "prompt_analyze_master", "ai_vision_model",
	"ai_report_model", "ai_report_temperature", "ai_report_max_tokens", "prompt_report_summary"} // the last four: the report insight (M6)

func TestAISettingsListDefaults(t *testing.T) {
	env := testutil.New(t)
	v := getSettings(t, env, full)
	// the settings of the later features (the exam's, in recruit_exam_settings_test.go) share the whitelist
	allKeys := append(append([]string{}, settingKeys...), examSettingKeys...)
	if len(v.Values) != len(allKeys) || len(v.Defaults) != len(allKeys) {
		t.Fatalf("the whitelist is %v, got %d values", allKeys, len(v.Values))
	}
	for _, k := range allKeys {
		if _, ok := v.Values[k]; !ok {
			t.Errorf("no value for %s", k)
		}
	}
	if v.Values["ai_clean_temperature"] != "0.2" || v.Values["ai_clean_max_tokens"] != "6000" || v.Values["ai_analyze_master_temperature"] != "0.3" ||
		v.Values["ai_analyze_master_max_tokens"] != "5000" || v.Values["ai_clean_model"] != "" || v.Values["ai_vision_model"] != "" {
		t.Errorf("rims' defaults: %v", v.Values)
	}
	if !strings.Contains(v.Values["prompt_clean_master"], "你是简历清洗大师") || !strings.Contains(v.Values["prompt_analyze_master"], "你是企业 HR 招聘分析大师") ||
		v.Defaults["prompt_clean_master"] != v.Values["prompt_clean_master"] {
		t.Error("the prompts' defaults are the code's text, shown as the value")
	}
	if len(v.Overridden) != 0 || v.EnvModel != "fake-model" || !v.AIConfigured {
		t.Errorf("overridden %v env_model %q configured %v", v.Overridden, v.EnvModel, v.AIConfigured)
	}
	// the API key and the base URL are not settings
	for k := range v.Values {
		if strings.Contains(k, "key") || strings.Contains(k, "url") {
			t.Errorf("%s must not be a setting", k)
		}
	}
	if strings.Contains(string(env.Do(t, full, "GET", "/api/recruit/settings", nil).Body), "fake-ai-key") {
		t.Error("the API key must never be shown")
	}
}

func TestAISettingsAreSavedAndResetPerKey(t *testing.T) {
	env := testutil.New(t)
	r := putSetting(env, t, full, "ai_clean_temperature", " 0.5 ")
	want(t, r, 200)
	var v settingsView
	r.Decode(t, &v)
	if v.Values["ai_clean_temperature"] != "0.5" || len(v.Overridden) != 1 || v.Overridden[0] != "ai_clean_temperature" || v.Defaults["ai_clean_temperature"] != "0.2" {
		t.Errorf("saved: %+v", v)
	}
	if got := env.QueryInt(t, `SELECT count(*) FROM recruit_settings WHERE key = 'ai_clean_temperature' AND value = '0.5' AND updated_by_user_id = 't-full'`); got != 1 {
		t.Error("the value and who saved it are stored")
	}
	want(t, putSetting(env, t, full, "ai_clean_max_tokens", "8000"), 200)
	want(t, putSetting(env, t, full, "ai_clean_model", "deepseek-chat"), 200)
	if v := getSettings(t, env, full); len(v.Overridden) != 3 || v.Values["ai_clean_max_tokens"] != "8000" || v.Values["ai_clean_model"] != "deepseek-chat" {
		t.Errorf("%+v", v)
	}
	// the temperature 0 is a value
	want(t, putSetting(env, t, full, "ai_clean_temperature", "0"), 200)
	if getSettings(t, env, full).Values["ai_clean_temperature"] != "0" {
		t.Error("0 is allowed")
	}

	r = env.Do(t, full, "DELETE", "/api/recruit/settings/ai_clean_temperature", nil)
	want(t, r, 200)
	r.Decode(t, &v)
	if v.Values["ai_clean_temperature"] != "0.2" || len(v.Overridden) != 2 {
		t.Errorf("reset: %+v", v)
	}
	if env.QueryInt(t, `SELECT count(*) FROM recruit_settings WHERE key = 'ai_clean_temperature'`) != 0 {
		t.Error("the row is gone")
	}
	want(t, env.Do(t, full, "DELETE", "/api/recruit/settings/ai_clean_temperature", nil), 200) // nothing to reset is fine

	// a prompt saved empty is no prompt: the override goes and the editor shows the default in use
	want(t, putSetting(env, t, full, "prompt_clean_master", "你是简历清洗大师（自定义）。只输出 JSON。"), 200)
	r = putSetting(env, t, full, "prompt_clean_master", "   ")
	want(t, r, 200)
	r.Decode(t, &v)
	if v.Values["prompt_clean_master"] != v.Defaults["prompt_clean_master"] || v.Values["prompt_clean_master"] == "" {
		t.Errorf("an empty prompt shows the default: %q", v.Values["prompt_clean_master"])
	}
	for _, k := range v.Overridden {
		if k == "prompt_clean_master" {
			t.Error("an empty prompt is not an override")
		}
	}
}

func TestAISettingsAreValidated(t *testing.T) {
	env := testutil.New(t)
	bad := func(key, value, code string, details map[string]any) {
		t.Helper()
		wantCoded(t, putSetting(env, t, full, key, value), 400, code, details)
	}
	for _, k := range []string{"ai_clean_temperature", "ai_analyze_master_temperature"} {
		bad(k, "1.6", "RECRUIT_SETTING_INVALID", map[string]any{"key": k, "min": float64(0), "max": 1.5})
		bad(k, "-0.1", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
		bad(k, "warm", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
		bad(k, "", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
	}
	for _, k := range []string{"ai_clean_max_tokens", "ai_analyze_master_max_tokens"} {
		bad(k, "999", "RECRUIT_SETTING_INVALID", map[string]any{"key": k, "min": float64(1000), "max": float64(16000)})
		bad(k, "16001", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
		bad(k, "2500.5", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
	}
	for _, k := range []string{"ai_clean_model", "ai_analyze_model", "ai_vision_model"} {
		bad(k, strings.Repeat("m", 129), "RECRUIT_SETTING_INVALID", map[string]any{"key": k, "max": float64(128)})
		bad(k, "two words", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
	}
	for _, k := range []string{"prompt_clean_master", "prompt_analyze_master"} {
		bad(k, strings.Repeat("JSON", 5001), "RECRUIT_SETTING_INVALID", map[string]any{"key": k, "max": float64(20000)})
		bad(k, "一个没有提到输出格式的提示词", "RECRUIT_SETTING_INVALID", map[string]any{"key": k})
	}
	// unknown keys, the secrets among them, are not stored
	for _, k := range []string{"deepseek_api_key", "ai_api_key", "ai_base_url", "nope", "AI_CLEAN_MODEL"} {
		wantErr(t, putSetting(env, t, full, k, "x"), 400, "RECRUIT_SETTING_UNKNOWN")
		wantErr(t, env.Do(t, full, "DELETE", "/api/recruit/settings/"+k, nil), 400, "RECRUIT_SETTING_UNKNOWN")
	}
	wantErr(t, env.Do(t, full, "PUT", "/api/recruit/settings/ai_clean_model", "{nope"), 400, "REQUEST_BODY_INVALID")
	if n := env.QueryInt(t, `SELECT count(*) FROM recruit_settings`); n != 0 {
		t.Errorf("%d rows stored by refused requests", n)
	}
}

func TestAISettingsPermissions(t *testing.T) {
	env := testutil.New(t)
	for _, who := range []testutil.Identity{recA, recView, noPerm} {
		if r := env.Do(t, who, "GET", "/api/recruit/settings", nil); r.Status != 403 {
			t.Errorf("GET: %s", r)
		}
		if r := putSetting(env, t, who, "ai_clean_model", "x"); r.Status != 403 {
			t.Errorf("PUT: %s", r)
		}
		if r := env.Do(t, who, "DELETE", "/api/recruit/settings/ai_clean_model", nil); r.Status != 403 {
			t.Errorf("DELETE: %s", r)
		}
	}
	if r := env.Do(t, testutil.Anonymous, "GET", "/api/recruit/settings", nil); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	if r := putSetting(env, t, testutil.Anonymous, "ai_clean_model", "x"); r.Status != 401 {
		t.Errorf("anonymous: %s", r)
	}
	want(t, env.Do(t, testutil.Admin, "GET", "/api/recruit/settings", nil), 200)
	want(t, putSetting(env, t, testutil.Admin, "ai_clean_model", "admin-model"), 200)
	if n := env.QueryInt(t, `SELECT count(*) FROM recruit_settings WHERE value = 'x'`); n != 0 {
		t.Error("a refused request stored something")
	}
}

// What an administrator saves is what the next AI call uses: models, temperatures, token limits and the prompts of the
// two masters; resetting brings the defaults back.
func TestSavedAISettingsReachTheModel(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	for k, v := range map[string]string{
		"ai_clean_model": "clean-x", "ai_clean_temperature": "0.7", "ai_clean_max_tokens": "7000", "prompt_clean_master": "你是简历清洗大师（自定义版）。只输出 JSON。",
		"ai_analyze_model": "analyze-y", "ai_analyze_master_temperature": "0", "ai_analyze_master_max_tokens": "4000", "prompt_analyze_master": "你是企业 HR 招聘分析大师（自定义版）。只输出 JSON。",
	} {
		want(t, putSetting(env, t, full, k, v), 200)
	}
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-7001"))
	if c := firstEvent(evs, "clean_calling"); c.str("model") != "clean-x" {
		t.Errorf("clean_calling names the model in use: %v", c)
	}
	env.DrainRecruit(t)
	var clean, analyze *fakeai.Request
	for _, c := range env.FakeAI.Calls() {
		c := c
		switch c.Kind {
		case fakeai.KindClean:
			clean = &c
		case fakeai.KindAnalyze:
			analyze = &c
		}
	}
	if clean == nil || clean.Model != "clean-x" || *clean.Temperature != 0.7 || clean.MaxTokens != 7000 || !strings.Contains(clean.System, "自定义版") {
		t.Errorf("cleaning master call: %+v", clean)
	}
	if analyze == nil || analyze.Model != "analyze-y" || *analyze.Temperature != 0 || analyze.MaxTokens != 4000 || !strings.Contains(analyze.System, "自定义版") {
		t.Errorf("analysis master call (a temperature of 0 is sent as 0): %+v", analyze)
	}

	for _, k := range settingKeys {
		want(t, env.Do(t, full, "DELETE", "/api/recruit/settings/"+k, nil), 200)
	}
	env.FakeAI.Reset()
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("李四", "138-0000-7002"))
	savedID(t, evs)
	env.DrainRecruit(t)
	for _, c := range env.FakeAI.Calls() {
		if c.Model != "fake-model" || strings.Contains(c.System, "自定义版") {
			t.Errorf("after the reset the defaults are used: %+v", c)
		}
		if c.Kind == fakeai.KindClean && (*c.Temperature != 0.2 || c.MaxTokens != 6000) {
			t.Errorf("clean: %v %d", *c.Temperature, c.MaxTokens)
		}
	}
}

func pngFile(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 60))
	for x := 0; x < 40; x++ {
		img.Set(x, x, color.Black)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The vision path: a picture resume is transcribed by the vision model and then goes through the cleaning master.
// With no vision model set that is the environment's AI_MODEL (the test app's "fake-model"), not "off"; a model set
// in the settings takes over, and resetting it returns to the environment's. (With no AI_MODEL at all the path is
// off: see TestReadResumeOfAPictureNeedsTheVisionModel in the recruit package, the test app always has a model.)
func TestVisionModelSettingEnablesPictureResumes(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	jobF := map[string]string{"job_id": itoa(job)}
	pic := pngFile(t)

	want(t, putSetting(env, t, full, "ai_vision_model", "vision-z"), 200)
	_, evs := intakeUpload(t, env, recA, jobF, "scan.png", pic)
	if got := collapse(stagesOf(evs)); strings.Join(got, ",") != "open,vision,text_extracted,clean_init,clean_calling,delta,clean_parsing,clean_done,saved,done" {
		t.Fatalf("events: %v", got)
	}
	id := savedID(t, evs)
	if env.FakeAI.Count(fakeai.KindVision) != 1 {
		t.Fatalf("one transcription: %d", env.FakeAI.Count(fakeai.KindVision))
	}
	for _, c := range env.FakeAI.Calls() {
		if c.Kind == fakeai.KindVision && (c.Model != "vision-z" || c.Images != 1) {
			t.Errorf("the vision call: %+v", c)
		}
	}
	if phoneOf(t, env, id) != "13700000099" || !strings.Contains(cstr(t, env, id, "resume_text"), "图像识别候选人") || !strings.HasSuffix(cstr(t, env, id, "resume_file_key"), ".png") {
		t.Errorf("the transcription goes through the normal clean master: %s", cstr(t, env, id, "to_jsonb(candidates)"))
	}
	if !sameBytes(readStored(t, env, cstr(t, env, id, "resume_file_key")), pic) {
		t.Error("the picture itself is the stored file")
	}

	// when the vision model fails, or answers with something that is not a resume, the file is refused
	for name, setup := range map[string]func(){
		"provider error": func() { env.FakeAI.SetMode(fakeai.KindVision, fakeai.ModeError, 0) },
		"not a resume": func() {
			env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
				if r.Kind == fakeai.KindVision {
					return &fakeai.Reply{Content: "抱歉，我无法识别这张图片。"}
				}
				return nil
			})
		},
	} {
		env.FakeAI.Reset()
		setup()
		before := countCandidates(t, env)
		_, evs := intakeUpload(t, env, recA, jobF, "scan2.png", pic)
		wantStreamError(t, evs, "RECRUIT_RESUME_UNREADABLE")
		if countCandidates(t, env) != before || env.FakeAI.Count(fakeai.KindClean) != 0 {
			t.Errorf("%s: nothing is saved and the cleaning master is not asked", name)
		}
	}

	// clearing the setting goes back to the environment's model; it does not close the path
	want(t, env.Do(t, full, "DELETE", "/api/recruit/settings/ai_vision_model", nil), 200)
	env.FakeAI.Reset()
	intakeUpload(t, env, recA, jobF, "scan3.png", pic) // (the same phone as the first: a duplicate, which does not matter here)
	if env.FakeAI.Count(fakeai.KindVision) != 1 {
		t.Fatalf("one transcription: %d", env.FakeAI.Count(fakeai.KindVision))
	}
	for _, c := range env.FakeAI.Calls() {
		if c.Kind == fakeai.KindVision && c.Model != "fake-model" {
			t.Errorf("after the reset the vision call goes to %q", c.Model)
		}
	}
}

// With nothing set the environment's model (the test app's "fake-model") reads a picture resume.
func TestVisionModelDefaultsToTheEnvironmentModel(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "scan.png", pngFile(t))
	savedID(t, evs)
	c := env.FakeAI.Calls()
	if len(c) == 0 || c[0].Kind != fakeai.KindVision || c[0].Model != "fake-model" || c[0].Images != 1 {
		t.Fatalf("the default vision model is AI_MODEL: %+v", c)
	}
}
