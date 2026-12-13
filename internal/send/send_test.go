/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package send

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/loki/pkg/push"
	"github.com/stretchr/testify/assert"
)

var config = &SendConfig{
	MinBackoff:     minBackoff,
	MaxBackoff:     10 * time.Second,
	MaxRetries:     3,
	RequestTimeout: requestTimeout,
	MaxErrBody:     maxErrBody,
}

func sendHttpPostReturns2xxStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, r.Header.Get("Content-Type"), "application/x-protobuf")
		assert.Equal(t, r.Header.Get("User-Agent"), "loki-push-client/0.1.0")
		assert.Equal(t, r.Header.Get("X-Scope-OrgID"), "tenant id")

		defer func() { _ = r.Body.Close() }()
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, string(body), "Payload")

		w.WriteHeader(http.StatusAccepted)
	}))

	endpoint := server.URL + "/loki/loki/api/v1/push"
	status, err := httpPost("tenant id", endpoint, &http.Client{}, []byte("Payload"), config)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, status)
}

func sendHttpPostReturnsErrorWhenRequestFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, err := w.Write([]byte("Something went wrong"))
		if err != nil {
			t.Fatal(err)
		}
	}))

	endpoint := server.URL + "/loki/loki/api/v1/push"
	status, err := httpPost("", endpoint, &http.Client{}, []byte("Payload"), config)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "server returned HTTP status 400 Bad Request (400): Something went wrong")
	assert.Equal(t, http.StatusBadRequest, status)
}

func sendPushReturnsErrorWhenRequestFails(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))

	endpoint := server.URL + "/loki/loki/api/v1/push"
	err := Push("test", "", endpoint, &http.Client{}, &push.PushRequest{}, nil)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "final error sending test (status 400):")
	assert.Equal(t, int32(1), requests.Load())
}

func sendPushRetriesWhenLokiHasLoad(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))

	buffer := bytes.NewBufferString("")
	handler := slog.NewTextHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(handler)
	slog.SetDefault(logger)

	endpoint := server.URL + "/loki/loki/api/v1/push"
	err := Push("test", "", endpoint, &http.Client{}, &push.PushRequest{}, config)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "final error sending test (status 429):")
	assert.Equal(t, int32(3), requests.Load())
	assert.Contains(t, buffer.String(), "error sending test, will retry")
}

func TestSend(t *testing.T) {
	t.Run("send.httpPost returns 2xx status code", sendHttpPostReturns2xxStatusCode)
	t.Run("send.httpPost returns error when request fails", sendHttpPostReturnsErrorWhenRequestFails)
	t.Run("send.Push returns error when request fails", sendPushReturnsErrorWhenRequestFails)
	t.Run("send.Push retries when loki has load", sendPushRetriesWhenLokiHasLoad)
}
