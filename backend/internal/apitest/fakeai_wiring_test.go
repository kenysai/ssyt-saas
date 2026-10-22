//go:build integration

package apitest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"go.uber.org/zap"
)

// The environment carries a fake AI provider that the app's AI settings point at, and every test starts with it
// clean: the intake tests count calls and script failures, and must not see another test's.
func TestFakeAIIsPartOfTheEnvironmentAndResetForEveryTest(t *testing.T) {
	env := testutil.New(t)
	if env.FakeAI == nil || !strings.HasPrefix(env.FakeAI.URL, "http://127.0.0.1:") {
		t.Fatalf("FakeAI = %+v: it must be a local server, never a real provider", env.FakeAI)
	}
	client := aiclient.New("fake-ai-key", env.FakeAI.URL, "fake-model", 5*time.Second, zap.NewNop())
	env.FakeAI.SetMode(fakeai.KindClean, fakeai.ModeError, 0)
	env.FakeAI.Script(func(fakeai.Request) *fakeai.Reply { return &fakeai.Reply{Content: "scripted"} })
	res, err := client.Complete(context.Background(), "t", aiclient.CallOptions{}, "你是简历清洗大师", "x")
	if err != nil || res.Content != "scripted" || env.FakeAI.Count(fakeai.KindClean) != 1 {
		t.Fatalf("res=%q err=%v clean calls=%d", res.Content, err, env.FakeAI.Count(fakeai.KindClean))
	}

	env = testutil.New(t) // what every test starts with
	if n := len(env.FakeAI.Calls()); n != 0 {
		t.Errorf("%d calls survived the reset", n)
	}
	res, err = client.Complete(context.Background(), "t", aiclient.CallOptions{JSONMode: true}, "你是简历清洗大师", "# 候选人简历原文（x）\n姓名：测试戊\n\n请按系统要求")
	if err != nil || !strings.Contains(res.Content, "cleaned_resume_text") {
		t.Errorf("after the reset the fake answers by default again (no script, no error mode): %q, %v", res.Content, err)
	}
}
