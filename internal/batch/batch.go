/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package batch

import (
	"net/http"
	"time"

	"github.com/grafana/loki/pkg/push"
	"github.com/tschaefer/loki-push-client/internal/entry"
	"github.com/tschaefer/loki-push-client/internal/send"
)

const (
	MaxSize  = 1024 * 1024
	WaitTime = time.Second
)

type LokiBatch struct {
	Streams   map[string]*push.Stream
	Size      int
	CreatedAt time.Time
}

func New(lokiEntry entry.LokiEntry) *LokiBatch {
	batch := &LokiBatch{
		Streams:   make(map[string]*push.Stream),
		CreatedAt: time.Now(),
	}
	batch.AddEntry(lokiEntry)
	return batch
}

func (b *LokiBatch) AddEntry(lokiEntry entry.LokiEntry) {
	b.Size += len(lokiEntry.Entry.Line)
	labels := lokiEntry.Labels.String()
	if stream, ok := b.Streams[labels]; ok {
		stream.Entries = append(stream.Entries, lokiEntry.Entry)
		return
	}
	b.Streams[labels] = &push.Stream{
		Labels:  labels,
		Entries: []push.Entry{lokiEntry.Entry},
	}
}

func Send(tenantID string, batch *LokiBatch, endpoint string, httpClient *http.Client) error {
	request := &push.PushRequest{
		Streams: make([]push.Stream, 0, len(batch.Streams)),
	}

	for _, stream := range batch.Streams {
		request.Streams = append(request.Streams, *stream)
	}

	return send.Push("batch", tenantID, endpoint, httpClient, request, nil)
}
