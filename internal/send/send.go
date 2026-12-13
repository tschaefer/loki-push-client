/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package send

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"time"

	"github.com/gogo/protobuf/proto"
	"github.com/golang/snappy"
	"github.com/grafana/loki/pkg/push"
)

const (
	minBackoff     = 500 * time.Millisecond
	maxBackoff     = 5 * time.Minute
	maxRetries     = 10
	requestTimeout = 10 * time.Second
	maxErrBody     = 1024
)

type SendConfig struct {
	MinBackoff     time.Duration
	MaxBackoff     time.Duration
	MaxRetries     int
	RequestTimeout time.Duration
	MaxErrBody     int64
}

// Push marshals and sends a Loki push request, retrying transient failures.
func Push(description, tenantID, endpoint string, httpClient *http.Client, request *push.PushRequest, config *SendConfig) error {
	if config == nil {
		config = &SendConfig{
			MinBackoff:     minBackoff,
			MaxBackoff:     maxBackoff,
			MaxRetries:     maxRetries,
			RequestTimeout: requestTimeout,
			MaxErrBody:     maxErrBody,
		}
	}

	encoded, err := proto.Marshal(request)
	if err != nil {
		return fmt.Errorf("error encoding %s: %w", description, err)
	}
	encoded = snappy.Encode(nil, encoded)

	backoffMin := config.MinBackoff
	backoffMax := config.MinBackoff * 2

	var status int
	for retries := range config.MaxRetries {
		status, err = httpPost(tenantID, endpoint, httpClient, encoded, config)
		if err == nil {
			return nil
		}
		if status > 0 && status != http.StatusTooManyRequests && status/100 != 5 {
			break
		}
		slog.Warn("error sending "+description+", will retry", "status", status, "error", err)
		if retries == config.MaxRetries-1 {
			break
		}
		delay := backoffMin
		if backoffMax > backoffMin {
			delay += time.Duration(rand.Int63n(int64(backoffMax - backoffMin)))
		}
		time.Sleep(delay)
		if backoffMax < config.MaxBackoff {
			backoffMin = min(backoffMin*2, maxBackoff)
			backoffMax = min(backoffMax*2, maxBackoff)
		}
	}
	if err != nil {
		return fmt.Errorf("final error sending %s (status %d): %w", description, status, err)
	}
	return nil
}

func httpPost(tenantID, endpoint string, httpClient *http.Client, payload []byte, config *SendConfig) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), config.RequestTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return -1, err
	}

	request.Header.Set("Content-Type", "application/x-protobuf")
	request.Header.Set("User-Agent", "loki-push-client/0.1.0")
	if tenantID != "" {
		request.Header.Set("X-Scope-OrgID", tenantID)
	}

	response, err := httpClient.Do(request)
	if err != nil {
		return -1, err
	}

	defer func() {
		if err := response.Body.Close(); err != nil {
			slog.Error("error closing response body", "error", err)
		}
	}()

	if response.StatusCode/100 != 2 {
		scanner := bufio.NewScanner(io.LimitReader(response.Body, config.MaxErrBody))
		line := ""
		if scanner.Scan() {
			line = scanner.Text()
		}
		return response.StatusCode, fmt.Errorf("server returned HTTP status %s (%d): %s", response.Status, response.StatusCode, line)
	}

	return response.StatusCode, nil
}
