//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func TestConfigDuplicateName409(t *testing.T) {
	for _, base := range []string{"/api/position-configs", "/api/tech-stack-configs"} {
		t.Run(base, func(t *testing.T) {
			env := testutil.New(t)
			// config tables are not reset between tests: use unique names and clean up
			sfx := time.Now().Format("150405.000000")
			a, b, g := "Alpha-"+sfx, "Beta-"+sfx, "Gamma-"+sfx
			t.Cleanup(func() {
				table := map[string]string{"/api/position-configs": "position_configs", "/api/tech-stack-configs": "tech_stack_configs"}[base]
				env.Exec(t, "DELETE FROM "+table+" WHERE name IN ($1,$2,$3)", a, b, g)
			})
			r := env.Do(t, testutil.Admin, "POST", base, map[string]any{"name": a})
			want(t, r, 201)
			want(t, env.Do(t, testutil.Admin, "POST", base, map[string]any{"name": a}), 409)

			r2 := env.Do(t, testutil.Admin, "POST", base, map[string]any{"name": b})
			want(t, r2, 201)
			id2 := idOf(r2.Map(t))
			// renaming Beta to the taken name -> 409; a fresh name still works
			want(t, env.Do(t, testutil.Admin, "PUT", base+"/"+itoa(id2), map[string]any{"name": a}), 409)
			want(t, env.Do(t, testutil.Admin, "PUT", base+"/"+itoa(id2), map[string]any{"name": g}), 200)
		})
	}
}
