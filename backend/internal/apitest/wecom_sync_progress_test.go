//go:build integration

package apitest

import (
	"strconv"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

// The sync must answer at once and report progress on the record, not hold the request open: a full org
// sync takes as long as WeCom takes, and the page draws a bar from the record it can already see.
func TestWeComSyncStartsImmediatelyAndRecordsItsProgress(t *testing.T) {
	env := testutil.New(t)

	var started struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	resp := env.Do(t, testutil.Admin, "POST", "/api/wecom/sync/departments", nil)
	if resp.Status != 200 {
		t.Fatalf("starting a sync: status %d, body %s", resp.Status, resp.Body)
	}
	resp.Decode(t, &started)
	if started.ID == 0 || started.Status != "running" {
		t.Fatalf("start = %+v, want a running record", started)
	}

	// It finishes on its own, and the record carries the counts the page's bar was reading.
	deadline := time.Now().Add(15 * time.Second)
	for {
		var rec struct {
			Status       string `json:"status"`
			TotalCount   int    `json:"total_count"`
			SuccessCount int    `json:"success_count"`
		}
		env.Do(t, testutil.Admin, "GET", "/api/wecom/sync/records/"+strconv.Itoa(started.ID), nil).Decode(t, &rec)
		if rec.Status == "completed" {
			if rec.TotalCount == 0 {
				t.Error("a completed run reported no total: the bar had nothing to measure against")
			}
			if env.QueryInt(t, `SELECT count(*) FROM wecom_sync_pending_changes`) == 0 {
				t.Error("the run staged nothing")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the run did not finish: last status %q", rec.Status)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
