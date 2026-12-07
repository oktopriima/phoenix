package httpclient

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultTimeout bounds one request, including reading the response body.
const DefaultTimeout = 30 * time.Second

type Client interface {
	// Post sends body to url with headers and returns the http status code and the raw response body.
	// The error is only set when the request couldn't be sent or its response couldn't be read;
	// a non-2xx status is returned as is, for the caller to judge.
	Post(ctx context.Context, url, body string, headers map[string]string) (int, string, error)
}

type client struct {
	http *http.Client
}

// NewClient builds a Client whose requests time out after timeout.
func NewClient(timeout time.Duration) Client {
	return &client{http: &http.Client{Timeout: timeout}}
}

func (c *client) Post(ctx context.Context, url, body string, headers map[string]string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		return 0, "", fmt.Errorf("failed to build request to %s: %w", url, err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("failed to call %s: %w", url, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", fmt.Errorf("failed to read response from %s: %w", url, err)
	}

	return resp.StatusCode, string(respBody), nil
}
