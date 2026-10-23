package recruit

import (
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// RegisterPublicRoutes registers the pages that are opened from a link, without signing in: the interviewer's
// feedback link (the token in the path is the authorisation) and the offer link (the token and the candidate's
// phone digits are the credentials). Both send publicPageHeaders and are rate limited per client address.
func (h *Handler) RegisterPublicRoutes(api *gin.RouterGroup, redisClient *redis.Client) {
	h.registerInterviewFeedbackRoutes(api, redisClient)
	h.registerOfferLinkRoutes(api, redisClient)
	h.registerExamLinkRoutes(api, redisClient)
}
