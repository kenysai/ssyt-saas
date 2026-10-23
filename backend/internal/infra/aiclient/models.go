package aiclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"go.uber.org/zap"
)

// ModelInfo is one entry of the provider's model list. EndpointTypes is what some gateways add to say what a
// model is for (e.g. "image-generation"); nil when the provider does not say.
type ModelInfo struct {
	ID            string
	EndpointTypes []string
}

// ListModels reads GET {base}/models. The failures are the same typed ones as a chat call's (ErrNotConfigured,
// ErrTimeout, ErrCanceled, ErrNetwork, *StatusError, ErrBadResponse); none of their texts carries the key or the
// provider's answer.
func (c *Client) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	cctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	f := &inflight{parent: ctx, ctx: cctx, cancel: cancel}

	req, err := http.NewRequestWithContext(cctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if cerr := f.ctxErr(); cerr != nil {
			return nil, cerr
		}
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBodyBytes))
		if c.log != nil {
			c.log.Warn("ai model list rejected", zap.Int("status", resp.StatusCode))
		}
		return nil, &StatusError{Status: resp.StatusCode, Body: string(snippet)}
	}
	var parsed struct {
		Data []struct {
			ID            string   `json:"id"`
			EndpointTypes []string `json:"supported_endpoint_types"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&parsed); err != nil {
		if cerr := f.ctxErr(); cerr != nil {
			return nil, cerr
		}
		return nil, fmt.Errorf("%w: undecodable model list", ErrBadResponse)
	}
	out := make([]ModelInfo, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if m.ID != "" {
			out = append(out, ModelInfo{ID: m.ID, EndpointTypes: m.EndpointTypes})
		}
	}
	return out, nil
}
