package wecom

import (
	"testing"
	"time"
)

func TestPushEchoRemembersWithinTheWindowOnly(t *testing.T) {
	echo := NewPushEcho()
	now := time.Unix(1_700_000_000, 0)
	echo.now = func() time.Time { return now }

	echo.Remember("wx-1")
	if !echo.RecentlyPushed("wx-1") {
		t.Fatal("a member that was just written must be remembered")
	}
	if echo.RecentlyPushed("wx-2") {
		t.Errorf("an unrelated member must not be remembered")
	}

	now = now.Add(pushEchoTTL + time.Second)
	if echo.RecentlyPushed("wx-1") {
		t.Errorf("the echo must expire after %s", pushEchoTTL)
	}
}

// The store drops expired entries when a push is remembered, so it cannot grow without bound.
func TestPushEchoForgetsExpiredEntries(t *testing.T) {
	echo := NewPushEcho()
	now := time.Unix(1_700_000_000, 0)
	echo.now = func() time.Time { return now }

	echo.Remember("old")
	now = now.Add(pushEchoTTL + time.Minute)
	echo.Remember("new")

	echo.mu.Lock()
	_, stillThere := echo.at["old"]
	echo.mu.Unlock()
	if stillThere {
		t.Errorf("an expired entry stayed in the store")
	}
	if !echo.RecentlyPushed("new") {
		t.Errorf("the new entry was dropped")
	}
}

// A nil store (no push configured) and an empty userid are no-ops rather than panics.
func TestPushEchoNilAndEmptyAreSafe(t *testing.T) {
	var echo *PushEcho
	echo.Remember("wx-1")
	if echo.RecentlyPushed("wx-1") {
		t.Errorf("a nil store must report nothing")
	}

	loaded := NewPushEcho()
	loaded.Remember("")
	if loaded.RecentlyPushed("") {
		t.Errorf("an empty userid must not be remembered")
	}
}
