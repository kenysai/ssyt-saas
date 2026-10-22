package recruit

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler parses requests, calls the service and maps its errors to HTTP answers. Business rules live in the
// service.
type Handler struct {
	service *Service
	intake  *Intake // set by WithIntake; nil leaves the intake routes out
}

// NewHandler creates the handler.
func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// actor is the signed-in user.
func actor(c *gin.Context) Actor {
	a := Actor{ID: auth.GetUserID(c), IsAdmin: auth.IsAdmin(c)}
	if claims := auth.GetClaims(c); claims != nil {
		a.Name = claims.Name
	}
	if a.Name == "" {
		a.Name = a.ID
	}
	return a
}

// fail answers with the status and RECRUIT_* code of err.
func fail(c *gin.Context, err error) {
	var taken *PhoneTakenError
	var ve *ValidationError
	switch {
	case errors.As(err, &taken):
		var details any // no details at all when the holder is out of the requester's scope
		if taken.Conflict != nil {
			details = gin.H{"conflict": taken.Conflict}
		}
		response.Fail(c, http.StatusConflict, "RECRUIT_PHONE_TAKEN", taken.Error(), details)
		return
	case errors.As(err, &ve):
		details := gin.H{"field": ve.Field}
		if ve.Max > 0 {
			details["max"] = ve.Max
		}
		response.Fail(c, http.StatusBadRequest, ve.Code, ve.Message, details)
		return
	}
	for sentinel, spec := range errorSpecs {
		if errors.Is(err, sentinel) {
			response.Fail(c, spec.status, spec.code, sentinel.Error(), nil)
			return
		}
	}
	zap.L().Error("recruit request failed", zap.String("path", c.FullPath()), zap.Error(err))
	response.Error(c, apperrors.Internal)
}

// pathID reads the :id (or another) path parameter; one that is not a positive number is REQUEST_PARAM_INVALID
// {param}, like in every other module.
func pathID(c *gin.Context, name string) (int, bool) {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil || id < 1 {
		response.Error(c, apperrors.Param(name))
		return 0, false
	}
	return id, true
}

func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		response.BindError(c, err)
		return false
	}
	return true
}

// queryInt reads an optional integer query parameter; ok is false (and the 400 sent) when it is not a number.
func queryInt(c *gin.Context, name string) (n int, set bool, ok bool) {
	raw := c.Query(name)
	if raw == "" {
		return 0, false, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		response.Error(c, apperrors.Param(name))
		return 0, false, false
	}
	return n, true, true
}

func csv(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
