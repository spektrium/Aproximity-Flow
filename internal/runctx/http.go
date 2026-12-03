package runctx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// Do performs one HTTP request from this local context.
// TLS verification stays at the Go default. Credentials in the URL are rejected by the compiler.
func (l *Local) Do(ctx context.Context, method, rawURL string, headers map[string]string, body []byte, timeout time.Duration, limit int64) (int, []byte, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if limit < 1 {
		limit = 1
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return response.StatusCode, nil, err
	}
	if int64(len(payload)) > limit {
		return response.StatusCode, nil, errors.New("response is larger than the limit")
	}
	return response.StatusCode, payload, nil
}
