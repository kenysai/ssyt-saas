package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	tokenCacheKey    = "wecom:access_token:%s"
	tokenCacheTTL    = 7000 // seconds, WeCom token expires in 7200s
	tokenRefreshLock = "wecom:token_lock:%s"
)

// TokenManager manages WeCom access_token with Redis caching
type TokenManager struct {
	cfg    *Config
	redis  *redis.Client
	log    *zap.Logger
	client *http.Client

	// fallback memory cache for when Redis is unavailable
	memoryCache sync.Map
}

// NewTokenManager creates a new token manager
func NewTokenManager(cfg *Config, redis *redis.Client, log *zap.Logger) *TokenManager {
	return &TokenManager{
		cfg:    cfg,
		redis:  redis,
		log:    log,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// GetToken returns a valid access_token
func (tm *TokenManager) GetToken(ctx context.Context) (string, error) {
	cacheKey := fmt.Sprintf(tokenCacheKey, tm.cfg.Secret)

	// Try Redis first
	if tm.redis != nil {
		token, err := tm.redis.Get(ctx, cacheKey).Result()
		if err == nil && token != "" {
			return token, nil
		}
		if err != redis.Nil {
			tm.log.Warn("Redis get token failed", zap.Error(err))
		}
	}

	// Fallback to memory cache
	if cached, ok := tm.memoryCache.Load(cacheKey); ok {
		if entry, ok := cached.(*tokenEntry); ok && entry.expiredAt.After(time.Now()) {
			return entry.token, nil
		}
	}

	// Fetch new token from WeCom API
	return tm.refreshToken(ctx)
}

type tokenEntry struct {
	token     string
	expiredAt time.Time
}

type tokenResponse struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// refreshToken fetches a new access_token from WeCom API
func (tm *TokenManager) refreshToken(ctx context.Context) (string, error) {
	url := fmt.Sprintf("%s/gettoken?corpid=%s&corpsecret=%s",
		tm.cfg.APIBaseURL, tm.cfg.CorpID, tm.cfg.Secret)

	resp, err := tm.client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to request token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var result tokenResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if result.ErrCode != 0 {
		return "", fmt.Errorf("WeCom API error: %d - %s", result.ErrCode, result.ErrMsg)
	}

	if result.AccessToken == "" {
		return "", fmt.Errorf("empty access_token received")
	}

	// Cache the token
	cacheKey := fmt.Sprintf(tokenCacheKey, tm.cfg.Secret)
	expiredAt := time.Now().Add(time.Duration(result.ExpiresIn - 200) * time.Second)

	// Try Redis
	if tm.redis != nil {
		err := tm.redis.Set(ctx, cacheKey, result.AccessToken,
			time.Duration(tokenCacheTTL)*time.Second).Err()
		if err != nil {
			tm.log.Warn("Redis set token failed", zap.Error(err))
		}
	}

	// Always update memory cache as fallback
	tm.memoryCache.Store(cacheKey, &tokenEntry{
		token:     result.AccessToken,
		expiredAt: expiredAt,
	})

	tm.log.Info("WeCom token refreshed",
		zap.Int("expires_in", result.ExpiresIn),
		zap.Time("expired_at", expiredAt))

	return result.AccessToken, nil
}

// InvalidateToken clears the cached token
func (tm *TokenManager) InvalidateToken(ctx context.Context) error {
	cacheKey := fmt.Sprintf(tokenCacheKey, tm.cfg.Secret)

	tm.memoryCache.Delete(cacheKey)

	if tm.redis != nil {
		return tm.redis.Del(ctx, cacheKey).Err()
	}

	return nil
}