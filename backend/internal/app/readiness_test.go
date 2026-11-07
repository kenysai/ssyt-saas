package app

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestReadinessFailsIfAnyDependencyFails(t *testing.T) {
	for _, bad := range []int{-1, 0, 1} {
		probes := []func(context.Context) error{}
		for i := 0; i < 2; i++ {
			index := i
			probes = append(probes, func(context.Context) error {
				if index == bad {
					return errors.New("down")
				}
				return nil
			})
		}
		r := gin.New()
		r.GET("/ready", readiness(probes...))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/ready", nil))
		want := 200
		if bad >= 0 {
			want = 503
		}
		if w.Code != want {
			t.Fatalf("dependency %d: %d", bad, w.Code)
		}
	}
}
