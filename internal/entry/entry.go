/*
Copyright (c) Tobias Schäfer. All rights reserved.
Licensed under the MIT License, see LICENSE file in the project root for details.
*/
package entry

import (
	"net/http"
	"time"

	"github.com/grafana/loki/pkg/push"
	"github.com/prometheus/common/model"
	"github.com/tschaefer/loki-push-client/internal/send"
)

const lokiTenantKey = "__tenant_id__"

type LokiEntry struct {
	TenantID string
	Labels   model.LabelSet
	Entry    push.Entry
}

func Make(timestamp time.Time, line string, metadata push.LabelsAdapter, labels model.LabelSet) LokiEntry {
	tenantID := ""

	if value, ok := labels[lokiTenantKey]; ok {
		tenantID = string(value)
		labels = labels.Clone()
		delete(labels, lokiTenantKey)
	}

	return LokiEntry{
		TenantID: tenantID,
		Labels:   labels,
		Entry: push.Entry{
			Timestamp:          timestamp,
			Line:               line,
			StructuredMetadata: metadata,
		},
	}
}

// Send sends a Loki entry directly to the Loki push endpoint.
func Send(lokiEntry LokiEntry, endpoint string, httpClient *http.Client) error {
	request := &push.PushRequest{
		Streams: []push.Stream{{
			Labels:  lokiEntry.Labels.String(),
			Entries: []push.Entry{lokiEntry.Entry},
		}},
	}
	return send.Push("entry", lokiEntry.TenantID, endpoint, httpClient, request, nil)
}
