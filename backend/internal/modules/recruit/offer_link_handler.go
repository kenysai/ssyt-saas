package recruit

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	// the whole group: requests per client address per minute
	linkRequestsPerMinute = 60
	// wrong guesses per client address per hour, over all links
	linkFailuresPerHour = 20
	linkFailureWindow   = time.Hour
	linkFailurePrefix   = "ratelimit:offer-link-fail:"

	maxLinkBody       = 8 << 10   // verify, detail, decline
	maxLinkAcceptBody = 512 << 10 // accept carries the signature (at most 200 KB of PNG, as base64)
)

// RegisterPublicRoutes registers the routes the candidate uses without signing in, under /api/offer-link/:token.
// They are not behind authentication: the token and the phone digits are the credentials. rc is the Redis client
// the per-address limits use; nil skips them.
func (h *Handler) RegisterPublicRoutes(api *gin.RouterGroup, rc *redis.Client) {
	p := &publicOffer{service: h.service, limiter: &redisFailureLimiter{rc: rc}}
	g := api.Group("/offer-link", offerLinkHeaders, middleware.RateLimitByIP(rc, "offer-link", linkRequestsPerMinute, time.Minute))
	g.GET("/:token/meta", p.Meta)
	g.POST("/:token/verify", p.Verify)
	g.POST("/:token/detail", p.Detail)
	g.POST("/:token/accept", p.Accept)
	g.POST("/:token/decline", p.Decline)
}

// offerLinkHeaders: not cached, no referrer (the address carries the token), not indexed. Set before anything else
// runs, so the answers of the rate limit carry them too.
func offerLinkHeaders(c *gin.Context) {
	hd := c.Writer.Header()
	hd.Set("Cache-Control", "no-store")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Robots-Tag", "noindex")
	c.Next()
}

// publicOffer is the handler of the public offer link. Every query it makes sees every candidate (AllAccess): the
// candidate was entered by some HR, and the person with the link is not one of their users.
type publicOffer struct {
	service *Service
	limiter FailureLimiter
}

func (p *publicOffer) context(c *gin.Context) context.Context {
	return datascope.AllAccess(c.Request.Context())
}

func (p *publicOffer) request(c *gin.Context, phone4 string) LinkRequest {
	return LinkRequest{Token: c.Param("token"), Phone4: phone4, IP: c.ClientIP(), Limiter: p.limiter}
}

// body reads a JSON body of at most limit bytes into v; tooBig is the answer when it is longer.
func (p *publicOffer) body(c *gin.Context, limit int64, v any, tooBig error) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.ShouldBindJSON(v); err != nil {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			failOffer(c, tooBig)
			return false
		}
		response.BindError(c, err)
		return false
	}
	return true
}

// Meta handles GET /api/offer-link/:token/meta.
func (p *publicOffer) Meta(c *gin.Context) {
	meta, err := p.service.OfferLinkMeta(p.context(c), c.Param("token"))
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, meta)
}

type phoneBody struct {
	Phone4 string `json:"phone4"`
}

// Verify handles POST /api/offer-link/:token/verify.
func (p *publicOffer) Verify(c *gin.Context) {
	var req phoneBody
	if !p.body(c, maxLinkBody, &req, ErrOfferBodyTooLarge) {
		return
	}
	out, err := p.service.OfferLinkVerify(p.context(c), p.request(c, req.Phone4))
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, out)
}

// Detail handles POST /api/offer-link/:token/detail (a POST, so the digits are not in a URL that gets logged).
func (p *publicOffer) Detail(c *gin.Context) {
	var req phoneBody
	if !p.body(c, maxLinkBody, &req, ErrOfferBodyTooLarge) {
		return
	}
	out, err := p.service.OfferLinkDetail(p.context(c), p.request(c, req.Phone4))
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, out)
}

// Accept handles POST /api/offer-link/:token/accept.
func (p *publicOffer) Accept(c *gin.Context) {
	var req struct {
		Phone4        string `json:"phone4"`
		SignatureData string `json:"signature_data"`
	}
	if !p.body(c, maxLinkAcceptBody, &req, signatureTooLarge(maxSignatureKB)) {
		return
	}
	done, err := p.service.OfferLinkAccept(p.context(c), p.request(c, req.Phone4), req.SignatureData)
	if err != nil {
		failOffer(c, err)
		return
	}
	p.audited(c, "候选人通过自助链接接受 Offer", done)
	response.OK(c, gin.H{"ok": true})
}

// Decline handles POST /api/offer-link/:token/decline.
func (p *publicOffer) Decline(c *gin.Context) {
	var req struct {
		Phone4 string `json:"phone4"`
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	if !p.body(c, maxLinkBody, &req, ErrOfferBodyTooLarge) {
		return
	}
	done, err := p.service.OfferLinkDecline(p.context(c), p.request(c, req.Phone4), req.Reason, req.Note)
	if err != nil {
		failOffer(c, err)
		return
	}
	p.audited(c, "候选人通过自助链接婉拒 Offer", done)
	response.OK(c, gin.H{"ok": true})
}

// audited names a decision in the audit trail: which offer and candidate, never a name, a number or the signature.
func (p *publicOffer) audited(c *gin.Context, summary string, d *OfferLinkDecision) {
	audit.SetSummary(c, summary)
	audit.Detail(c, "offer_id", d.OfferID)
	audit.Detail(c, "candidate_id", d.CandidateID)
}

// redisFailureLimiter is the per-address counter of wrong guesses, in Redis. It fails open: when Redis does not
// answer nothing is counted and nobody is blocked, the lock of each offer remains.
type redisFailureLimiter struct{ rc *redis.Client }

func (l *redisFailureLimiter) key(ip string) string { return linkFailurePrefix + ip }

func (l *redisFailureLimiter) Blocked(ctx context.Context, ip string) bool {
	if l.rc == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	n, err := l.rc.Get(ctx, l.key(ip)).Int64()
	if err != nil { // redis.Nil: no failures yet; anything else: Redis is down, do not block
		return false
	}
	return n >= linkFailuresPerHour
}

func (l *redisFailureLimiter) Fail(ctx context.Context, ip string) {
	if l.rc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// one script, so the count and its expiry cannot be separated by a crash; a counter that has no expiry (left
	// by an older call) is given one by the next failure
	failScript.Run(ctx, l.rc, []string{l.key(ip)}, int64(linkFailureWindow/time.Millisecond))
}

var failScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 or redis.call('PTTL', KEYS[1]) < 0 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)
