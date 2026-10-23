//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// Somebody in the recycle bin is in no number of any report: not as a resume entered, not through the interviews,
// offers and hires that hang on them. Taking them out of the bin puts all of it back.
func TestRecycleBinIsInNoReportNumber(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	kit(t, env, "t-rep-own-a", job)
	kit(t, env, "t-rep-own-b", job)

	hrNumbers := func() map[string]float64 {
		res := repGet(t, env, testutil.Admin, "/hr-performance?fresh=1")
		out := map[string]float64{}
		for _, k := range []string{"team_new_resumes", "team_onboarded"} {
			out[k] = num(t, res, k)
		}
		for _, r := range res["rows"].([]any) {
			m := r.(map[string]any)
			for _, k := range []string{"new_resumes", "interviews_scheduled", "offers_sent", "onboarded", "active_candidates"} {
				out[m["user_id"].(string)+" "+k] += m[k].(float64)
			}
		}
		return out
	}
	read := func() map[string]map[string]float64 {
		out := map[string]map[string]float64{"hr": hrNumbers()}
		for _, p := range probes() {
			out[p.name] = probeNumbers(t, env, testutil.Admin, p)
		}
		return out
	}
	both := read()
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE created_by_user_id = 't-rep-own-b'`)
	binned := read()
	for name, nums := range binned {
		// the bin takes B's kit away: what is left is A's, which is half of both
		want := map[string]float64{}
		for k, v := range both[name] {
			want[k] = v / 2
		}
		if name == "hr" { // per recruiter: B's rows are gone with their numbers, A's stay
			want = map[string]float64{}
			for k, v := range both[name] {
				if len(k) >= 11 && k[:11] == "t-rep-own-b" {
					continue
				}
				if k == "team_new_resumes" || k == "team_onboarded" {
					v /= 2
				}
				want[k] = v
			}
			for k, v := range nums {
				if _, ok := want[k]; !ok && v != 0 {
					t.Errorf("hr: %s = %v appeared while the bin holds the person", k, v)
				}
			}
			for k, v := range want {
				if nums[k] != v {
					t.Errorf("hr %s: %v with B in the bin, want %v", k, nums[k], v)
				}
			}
			continue
		}
		// keys whose value does not halve (none in the kit: every figure is a count of the kit's people)
		if !sameNumbers(trimZero(nums), trimZero(want)) {
			t.Errorf("%s with B in the bin:\n got  %s\n want %s", name, renderNumbers(nums), renderNumbers(want))
		}
	}
	env.Exec(t, `UPDATE candidates SET deleted_at = NULL WHERE created_by_user_id = 't-rep-own-b'`)
	restored := read()
	for name := range both {
		if !sameNumbers(trimZero(both[name]), trimZero(restored[name])) {
			t.Errorf("%s after the restore:\n got  %s\n want %s", name, renderNumbers(restored[name]), renderNumbers(both[name]))
		}
	}
}

func trimZero(m map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k, v := range m {
		if v != 0 {
			out[k] = v
		}
	}
	return out
}
