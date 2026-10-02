package recruitment

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/gin-gonic/gin"
)

func TestRespondErrorMapsSentinels(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name string
		err  error
		want int
	}{
		{"job not found", ErrJobNotFound, http.StatusNotFound},
		{"wrapped candidate not found", fmt.Errorf("failed to load: %w", ErrCandidateNotFound), http.StatusNotFound},
		{"attachment not found", ErrAttachmentNotFound, http.StatusNotFound},
		{"offer not pending", ErrOfferNotPending, http.StatusConflict},
		{"wrapped offer not pending", fmt.Errorf("accept: %w", ErrOfferNotPending), http.StatusConflict},
		{"validation", invalidInput("title is required"), http.StatusBadRequest},
		{"stage transition", fmt.Errorf("%w from a to b", ErrInvalidStageChange), http.StatusBadRequest},
		{"duplicate phone", ErrCandidatePhoneExists, http.StatusBadRequest},
		{"upload too large", ErrUploadTooLarge, http.StatusRequestEntityTooLarge},
		{"wrapped upload too large", fmt.Errorf("%w (limit 20 MB)", ErrUploadTooLarge), http.StatusRequestEntityTooLarge},
		{"unsupported resume format", fmt.Errorf("failed to extract resume text: %w", resumetext.ErrUnsupportedFormat), http.StatusBadRequest},
		{"unknown", errors.New("boom"), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			respondError(c, tc.err)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestInvalidInputKeepsMessage(t *testing.T) {
	err := invalidInput("invalid start_date format: %v", "bad")
	if err.Error() != "invalid start_date format: bad" {
		t.Fatalf("unexpected message %q", err.Error())
	}
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatal("expected errors.Is(err, ErrInvalidInput)")
	}
}
