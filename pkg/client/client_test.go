package client

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/gogo/protobuf/proto"
	"github.com/golang/snappy"
	"github.com/grafana/loki/pkg/push"
	"github.com/prometheus/common/model"
)

func decodePushRequest(t *testing.T, request *http.Request) (*push.PushRequest, error) {
	t.Helper()

	payload, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	decoded, err := snappy.Decode(nil, payload)
	if err != nil {
		return nil, err
	}
	pushRequest := &push.PushRequest{}
	if err := proto.Unmarshal(decoded, pushRequest); err != nil {
		return nil, err
	}
	return pushRequest, nil
}

func clientSendEntryReturnsErrorWhenClientIsRunning(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClient(entrypoint, nil)
	err := client.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	err = client.SendEntry(time.Now(), "", nil, nil)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "loki push client is running; use AddEntry")
}

func clientSendEntryPushSingleLogRecord(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		assert.Equal(t, "/loki/loki/api/v1/push", r.URL.Path)
		assert.Equal(t, "tenant-a", r.Header.Get("X-Scope-OrgID"))

		pushRequest, err := decodePushRequest(t, r)
		assert.NoError(t, err)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		assert.Len(t, pushRequest.Streams, 1)
		assert.Len(t, pushRequest.Streams[0].Entries, 1)
		if len(pushRequest.Streams) != 1 || len(pushRequest.Streams[0].Entries) != 1 {
			return
		}

		stream := pushRequest.Streams[0]
		assert.Equal(t, stream.Labels, (model.LabelSet{"app": "test", "env": "prod"}).String())

		assert.Equal(t, "hello Loki", stream.Entries[0].Line)

		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClient(entrypoint, model.LabelSet{"app": "test"})
	client.TenantID = "tenant-a"
	defer client.Close()

	err := client.SendEntry(time.Unix(1, 0), "hello Loki", nil, model.LabelSet{"env": "prod"})
	assert.NoError(t, err)
	assert.Equal(t, int32(1), requests.Load())
}

func clientAddEntryEnqueuesLogRecords(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		pushRequest, err := decodePushRequest(t, r)
		assert.NoError(t, err)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		assert.Len(t, pushRequest.Streams, 1)
		assert.Len(t, pushRequest.Streams[0].Entries, 2)

		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClient(entrypoint, nil)
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{"first", "second"} {
		if err := client.AddEntry(time.Now(), line, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	client.Close()
	assert.Equal(t, int32(1), requests.Load())
}

func clientAddEntryFailsWhenClientNotRunning(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClient(entrypoint, nil)
	defer client.Close()

	err := client.AddEntry(time.Now(), "line", nil, nil)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "loki push client is not running; call Start or Run before AddEntry")
}

func clientStartReturnsErrorWhenClientIsAlreadyRunning(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClient(entrypoint, nil)
	err := client.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	err = client.Start()
	assert.Error(t, err)
	assert.ErrorContains(t, err, "loki push client is already running")
}

func clientRunLogsWarningWhenClientIsAlreadyRunning(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	entrypoint := server.URL + "/loki/loki/api/v1/push"
	client := NewLokiPushClientWithHttpClient(entrypoint, model.LabelSet{}, &http.Client{})
	err := client.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	buffer := bytes.NewBufferString("")
	handler := slog.NewTextHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(handler)
	slog.SetDefault(logger)

	client.Run()
	assert.Contains(t, buffer.String(), "loki push client is already running")
}

func TestClient(t *testing.T) {
	t.Run("client.SendEntry push single log record", clientSendEntryPushSingleLogRecord)
	t.Run("client.AddEntry enqueues log records", clientAddEntryEnqueuesLogRecords)
	t.Run("client.AddEntry fails when client not running", clientAddEntryFailsWhenClientNotRunning)
	t.Run("client.Start returns error when client is already running", clientStartReturnsErrorWhenClientIsAlreadyRunning)
	t.Run("client.SendEntry returns error when client is running", clientSendEntryReturnsErrorWhenClientIsRunning)
	t.Run("client.Run logs warning when client is already running", clientRunLogsWarningWhenClientIsAlreadyRunning)
}
