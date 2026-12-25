/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package client

import (
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/grafana/loki/pkg/push"
	"github.com/prometheus/common/model"
	"github.com/tschaefer/loki-push-client/internal/batch"
	"github.com/tschaefer/loki-push-client/internal/entry"
)

const (
	lokiTimeout = 10 * time.Second
)

type LokiPushClient struct {
	entrypoint string
	httpClient *http.Client
	labels     model.LabelSet
	entries    chan entry.LokiEntry
	quit       chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex
	running    bool
	TenantID   string
}

// NewLokiPushClientWithHttpClient creates a client for the Loki server push API endpoint with a custom HTTP client.
func NewLokiPushClientWithHttpClient(entrypoint string, labels model.LabelSet, httpClient *http.Client) *LokiPushClient {
	client := NewLokiPushClient(entrypoint, labels)
	client.httpClient = httpClient

	return client
}

// NewLokiPushClient creates a client for the Loki server push API endpoint.
func NewLokiPushClient(entrypoint string, labels model.LabelSet) *LokiPushClient {
	httpClient := &http.Client{
		Timeout: lokiTimeout,
	}

	client := &LokiPushClient{
		entrypoint: entrypoint,
		httpClient: httpClient,
		labels:     labels.Clone(),
		entries:    make(chan entry.LokiEntry),
		quit:       make(chan struct{}),
	}

	return client
}

// SendEntry sends one entry immediately without starting the background batcher.
func (c *LokiPushClient) SendEntry(timestamp time.Time, line string, metadata push.LabelsAdapter, labels model.LabelSet) error {
	c.mu.Lock()

	if c.running {
		c.mu.Unlock()
		return errors.New("loki push client is running; use AddEntry")
	}

	c.wg.Add(1)
	c.mu.Unlock()
	defer c.wg.Done()

	if c.TenantID != "" {
		if labels == nil {
			labels = model.LabelSet{}
		}

		labels[entry.LokiTenantKey] = model.LabelValue(c.TenantID)
	}

	lokiEntry := entry.Make(timestamp, line, metadata, c.labels.Merge(labels))

	return entry.Send(lokiEntry, c.entrypoint, c.httpClient)
}

// AddEntry queues an entry for the batcher. Start or Run must be called first.
func (c *LokiPushClient) AddEntry(timestamp time.Time, line string, metadata push.LabelsAdapter, labels model.LabelSet) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return errors.New("loki push client is not running; call Start or Run before AddEntry")
	}

	if c.TenantID != "" {
		if labels == nil {
			labels = model.LabelSet{}
		}

		labels[entry.LokiTenantKey] = model.LabelValue(c.TenantID)
	}

	lokiEntry := entry.Make(timestamp, line, metadata, c.labels.Merge(labels))

	c.entries <- lokiEntry

	return nil
}

// Close stops the batcher, flushes pending entries, and waits for active sends.
func (c *LokiPushClient) Close() {
	c.mu.Lock()

	if c.running {
		c.running = false
		close(c.quit)
	}

	c.mu.Unlock()
	c.wg.Wait()
}

// Start runs the batcher in its own goroutine. It is safe to call AddEntry as soon as Start returns.
func (c *LokiPushClient) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		return errors.New("loki push client is already running")
	}

	c.running = true
	c.wg.Add(1)

	go c.exec()

	return nil
}

// Run runs the batcher in the calling goroutine until Close is called.
func (c *LokiPushClient) Run() {
	c.mu.Lock()

	if c.running {
		c.mu.Unlock()
		slog.Warn("loki push client is already running")
		return
	}

	c.running = true
	c.wg.Add(1)
	c.mu.Unlock()

	c.exec()
}

func (c *LokiPushClient) exec() {
	defer c.wg.Done()

	batches := make(map[string]*batch.LokiBatch)
	flush := func(tenantID string, currentBatch *batch.LokiBatch) {
		if err := batch.Send(tenantID, currentBatch, c.entrypoint, c.httpClient); err != nil {
			slog.Error("final error sending batch", "error", err)
		}
	}

	checkFrequency := max(batch.WaitTime/10, 10*time.Millisecond)
	ticker := time.NewTicker(checkFrequency)
	defer ticker.Stop()
	for {
		select {
		case <-c.quit:
			for tenantID, currentBatch := range batches {
				flush(tenantID, currentBatch)
			}
			return
		case entry := <-c.entries:
			currentBatch, ok := batches[entry.TenantID]
			if !ok {
				batches[entry.TenantID] = batch.New(entry)
				continue
			}
			if currentBatch.Size+len(entry.Entry.Line) > batch.MaxSize {
				flush(entry.TenantID, currentBatch)
				batches[entry.TenantID] = batch.New(entry)
				continue
			}
			currentBatch.AddEntry(entry)
		case <-ticker.C:
			for tenantID, currentBatch := range batches {
				if time.Since(currentBatch.CreatedAt) < batch.WaitTime {
					continue
				}
				flush(tenantID, currentBatch)
				delete(batches, tenantID)
			}
		}
	}
}
