package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
)

// Config holds WeCom API configuration
type Config struct {
	CorpID          string
	AgentID         int
	Secret          string
	Token           string // Callback token
	EncodingAESKey  string // Callback encoding AES key

	// API endpoints
	APIBaseURL string
}

// DefaultConfig returns default WeCom configuration
func DefaultConfig() *Config {
	return &Config{
		APIBaseURL: "https://qyapi.weixin.qq.com/cgi-bin",
	}
}

// Client is the WeCom API HTTP client
type Client struct {
	cfg         *Config
	tokenMgr    *TokenManager
	httpClient  *http.Client
	log         *zap.Logger
}

// NewClient creates a new WeCom API client
func NewClient(cfg *Config, tokenMgr *TokenManager, log *zap.Logger) *Client {
	return &Client{
		cfg:        cfg,
		tokenMgr:   tokenMgr,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		log:        log,
	}
}

// APIResponse is the base response structure from WeCom API
type APIResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

// IsSuccess checks if the API call was successful
func (r *APIResponse) IsSuccess() bool {
	return r.ErrCode == 0
}

// Error returns the error message if not successful
func (r *APIResponse) Error() string {
	if r.IsSuccess() {
		return ""
	}
	return fmt.Sprintf("WeCom API error: %d - %s", r.ErrCode, r.ErrMsg)
}

// withAccessToken appends access_token to path, using "&" when the path already
// carries a query string (e.g. "/user/getuserinfo?code=...").
func withAccessToken(path, token string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "access_token=" + url.QueryEscape(token)
}

// APIError is a non-zero errcode answered by WeCom. Callers can branch on Code
// (errors.As) without parsing the message.
type APIError struct {
	Code int
	Msg  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("WeCom API error: %d - %s", e.Code, e.Msg)
}

// DoRequest performs an HTTP request to WeCom API
func (c *Client) DoRequest(ctx context.Context, method, path string, body any, result any) error {
	token, err := c.tokenMgr.GetToken(ctx)
	if err != nil {
		return fmt.Errorf("failed to get token: %w", err)
	}

	endpoint := c.cfg.APIBaseURL + withAccessToken(path, token)

	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reqBody)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	c.log.Debug("WeCom API response",
		zap.String("path", path),
		zap.Int("status", resp.StatusCode),
		zap.String("body", string(respBody)))

	if err := json.Unmarshal(respBody, result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Check for API error
	if apiResp, ok := result.(APIResponse); !ok || !apiResp.IsSuccess() {
		// Try to parse as base response if result is not APIResponse
		var baseResp APIResponse
		if json.Unmarshal(respBody, &baseResp) == nil && !baseResp.IsSuccess() {
			// Token expired, invalidate and retry once
			if baseResp.ErrCode == 40014 || baseResp.ErrCode == 42001 {
				c.log.Warn("WeCom token expired, refreshing")
				_ = c.tokenMgr.InvalidateToken(ctx)
				return c.DoRequest(ctx, method, path, body, result)
			}
			return &APIError{Code: baseResp.ErrCode, Msg: baseResp.ErrMsg}
		}
	}

	return nil
}

// Get performs a GET request
func (c *Client) Get(ctx context.Context, path string, result any) error {
	return c.DoRequest(ctx, http.MethodGet, path, nil, result)
}

// Post performs a POST request
func (c *Client) Post(ctx context.Context, path string, body any, result any) error {
	return c.DoRequest(ctx, http.MethodPost, path, body, result)
}

// CorpID returns the configured CorpID.
func (c *Client) CorpID() string { return c.cfg.CorpID }

// AgentID returns the configured AgentID.
func (c *Client) AgentID() int { return c.cfg.AgentID }