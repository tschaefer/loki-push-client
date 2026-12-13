/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package entry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gogo/protobuf/proto"
	"github.com/golang/snappy"
	"github.com/grafana/loki/pkg/push"
	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
)

func entryMakeReturnsLokiEntry(t *testing.T) {
	now := time.Now()

	lokiEntry := Make(now, "log", nil, nil)
	assert.IsType(t, lokiEntry, LokiEntry{})
	assert.Equal(t, "", lokiEntry.TenantID)
	assert.Empty(t, lokiEntry.Labels)
	assert.Equal(t, now, lokiEntry.Entry.Timestamp)
	assert.Equal(t, "log", lokiEntry.Entry.Line)
	assert.Empty(t, lokiEntry.Entry.StructuredMetadata)
}

func entryMakePopsTenantIdFromLabel(t *testing.T) {
	lokiEntry := Make(time.Now(), "log", nil, model.LabelSet{"__tenant_id__": "Tenant"})
	assert.Equal(t, "Tenant", lokiEntry.TenantID)
	assert.Empty(t, lokiEntry.Labels)
}

func entrySendPushesLokiEntry(t *testing.T) {
	now := time.Now()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}

		decoded, err := snappy.Decode(nil, payload)
		if err != nil {
			t.Fatal(err)
		}

		pushRequest := &push.PushRequest{}
		if err := proto.Unmarshal(decoded, pushRequest); err != nil {
			t.Fatal(err)
		}

		assert.Len(t, pushRequest.Streams, 1)
		assert.Len(t, pushRequest.Streams[0].Entries, 1)

		entry := pushRequest.Streams[0].Entries[0]
		assert.True(t, now.Equal(entry.Timestamp.Local()))
		assert.Equal(t, "log", entry.Line)

		w.WriteHeader(http.StatusAccepted)
	}))

	endpoint := server.URL + "/loki/loki/api/v1/push"
	lokiEntry := Make(now, "log", nil, nil)
	err := Send(lokiEntry, endpoint, &http.Client{})
	assert.NoError(t, err)
}

func TestEntry(t *testing.T) {
	t.Run("entry.Make returns loki entry", entryMakeReturnsLokiEntry)
	t.Run("entry.Make pops tenant id from label", entryMakePopsTenantIdFromLabel)
	t.Run("entry.Send pushes loki entry", entrySendPushesLokiEntry)
}
