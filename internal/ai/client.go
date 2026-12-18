package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
)

var ErrUnavailable = errors.New("AI unavailable")

type Client struct {
	Provider  string
	Key       string
	Transport http.RoundTripper
}

func (c Client) post(ctx context.Context, path string, body, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPost, path, data, result)
}
func (c Client) request(ctx context.Context, method, path string, data []byte, result any) error {
	if c.Key == "" {
		return ErrUnavailable
	}
	base := "https://api.openai.com/v1/"
	switch c.Provider {
	case DeepSeek:
		if !(method == http.MethodGet && path == "user/balance") && !(method == http.MethodPost && (path == "responses" || path == "v1/tools/search")) {
			return ErrUnavailable
		}
		base = "https://api.deepseek.com/"
	case OpenAI, "":
		if method != http.MethodPost || (path != "responses" && path != "images/generations") {
			return ErrUnavailable
		}
	default:
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 120 * time.Second, Transport: c.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case 401, 403:
		return agent.ErrPermission
	case http.StatusPaymentRequired:
		return agent.ErrBalance
	case http.StatusTooManyRequests:
		var issue struct{ Error struct{ Type, Code string } }
		if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&issue) == nil && (issue.Error.Type == "insufficient_quota" || issue.Error.Code == "credit_balance_exhausted") {
			return agent.ErrBalance
		}
		return agent.ErrQuota
	default:
		return ErrUnavailable
	}
	limit := int64(2 << 20)
	if path == "images/generations" {
		limit = 24 << 20
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || json.Unmarshal(data, result) != nil {
		return ErrUnavailable
	}
	return nil
}

func (c Client) Image(ctx context.Context, prompt string) ([]byte, error) {
	var result struct {
		Data []struct {
			Image string `json:"b64_json"`
		}
	}
	err := c.post(ctx, "images/generations", map[string]any{"model": "gpt-image-1", "size": "1024x1024", "quality": "low", "prompt": prompt}, &result)
	if err != nil {
		return nil, err
	}
	if len(result.Data) == 0 {
		return nil, ErrUnavailable
	}
	return base64.StdEncoding.DecodeString(result.Data[0].Image)
}
