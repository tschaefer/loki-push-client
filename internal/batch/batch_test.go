/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package batch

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
	"github.com/tschaefer/loki-push-client/internal/entry"
)

func batchNewReturnsLokiBatch(t *testing.T) {
	lokiEntry := entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "value"})

	lokiBatch := New(lokiEntry)
	assert.IsType(t, lokiBatch, &LokiBatch{})
	assert.Len(t, lokiBatch.Streams, 1)
	assert.Equal(t, lokiBatch.Size, 3)
	assert.IsType(t, lokiBatch.CreatedAt, time.Time{})

	t.Log(lokiBatch)
}

func batchAddEntryAddsToExistingStreamWhenLabelsMatch(t *testing.T) {
	lokiEntry := entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "value"})
	lokiBatch := New(lokiEntry)

	lokiEntry = entry.Make(time.Now(), "another-log", nil, model.LabelSet{"label": "value"})
	lokiBatch.AddEntry(lokiEntry)

	assert.Len(t, lokiBatch.Streams, 1)
	assert.Len(t, lokiBatch.Streams["{label=\"value\"}"].Entries, 2)
	assert.Equal(t, lokiBatch.Size, 14)
}

func batchAddEntryAddsNewStreamWhenLabelsDoNotMatch(t *testing.T) {
	lokiEntry := entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "value"})
	lokiBatch := New(lokiEntry)

	lokiEntry = entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "another-value"})
	lokiBatch.AddEntry(lokiEntry)

	assert.Len(t, lokiBatch.Streams, 2)
	assert.Equal(t, lokiBatch.Size, 6)
}

func batchSendPushesLokiBatch(t *testing.T) {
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

		assert.Len(t, pushRequest.Streams, 2)
		assert.Len(t, pushRequest.Streams[0].Entries, 1)
		assert.Len(t, pushRequest.Streams[1].Entries, 1)

		entry := pushRequest.Streams[0].Entries[0]
		assert.Equal(t, "log", entry.Line)
		entry = pushRequest.Streams[1].Entries[0]
		assert.Equal(t, "log", entry.Line)

		w.WriteHeader(http.StatusAccepted)
	}))

	lokiEntry := entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "value"})
	lokiBatch := New(lokiEntry)

	lokiEntry = entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "another-value"})
	lokiBatch.AddEntry(lokiEntry)

	endpoint := server.URL + "/loki/loki/api/v1/push"
	err := Send("", lokiBatch, endpoint, &http.Client{})
	assert.NoError(t, err)
}

func batchSendReturnsErrorWhenPushFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))

	lokiEntry := entry.Make(time.Now(), "log", nil, model.LabelSet{"label": "value"})
	lokiBatch := New(lokiEntry)

	endpoint := server.URL + "/loki/loki/api/v1/push"
	err := Send("", lokiBatch, endpoint, &http.Client{})
	assert.Error(t, err)
	assert.ErrorContains(t, err, "final error sending batch (status 400): server returned HTTP status 400 Bad Request (400):")
}

func TestBatch(t *testing.T) {
	t.Run("batch.New returns loki batch", batchNewReturnsLokiBatch)
	t.Run("batch.AddEntry adds to existing stream when labels match", batchAddEntryAddsToExistingStreamWhenLabelsMatch)
	t.Run("batch.AddEntry adds new stream when labels do not match", batchAddEntryAddsNewStreamWhenLabelsDoNotMatch)
	t.Run("batch.Send pushes loki batch", batchSendPushesLokiBatch)
	t.Run("batch.Send returns error when push fails", batchSendReturnsErrorWhenPushFails)
}
