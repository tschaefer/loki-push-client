# Loki Push Client

[![Tag](https://img.shields.io/github/tag/tschaefer/loki-push-client.svg)](https://github.com/tschaefer/conntrackd/releases)
![Go Version](https://img.shields.io/badge/Go-%3E%3D%201.25-%23007d9c)
[![Contributors](https://img.shields.io/github/contributors/tschaefer/loki-push-client)](https://github.com/tschaefer/conntrackd/graphs/contributors)
[![License](https://img.shields.io/github/license/tschaefer/loki-push-client)](./LICENSE)

**loki-push-client** is a Go library and cli for pushing log entries to Loki,
supporting immediate single-entry and buffered pushes.

## Usage

CLI sends a single-entry to Loki.

```
Usage:
  loki-pcli LOGLINE [flags]

Examples:
  loki-pcli 'Starting script' \
    --labels host=sparrow.example.com,service=bash \
    --metadata level=info

Flags:
      --entrypoint string   Loki API push entrypoint
                            (default "http://localhost:3100/loki/api/v1/push")
  -h, --help                help for loki-pcli
      --labels strings      Loki entry labels
      --metadata strings    Loki entry structured metadata
      --tenant-id string    Loki Tenant ID
  -v, --version             version for loki-push-client
```

> [!IMPORTANT]
> The usage of [structured metadata](https://grafana.com/docs/loki/latest/get-started/labels/structured-metadata/#enable-or-disable-structured-metadata) must be supported by your Loki instance.

Create a client with the Loki server's push api endpoint and optional labels.

```go
endpoint := "https://loki.example.com/loki/loki/api/v1/push"
labels := model.LabelSet{"host": "sparrow.example.com"})
client, err := NewLokiPushClient(endpoint, labels)
if err != nil {
    return err
}
defer client.Close()
```

For an immediate single-entry push, call `SendEntry`.

```go
err = client.SendEntry(time.Now(), "service started", nil, nil)
```

For buffered pushes, start the background batcher and submit entries with
`AddEntry`. Entries are grouped by tenant and labels, then pusehd when a batch
reaches its size limit, its wait interval expires, or `Close` is called.
`Close` flushes pending entries and waits for outstanding pushes.


```go
if err := client.Start(); err != nil {
    slog.Error("Failed to start batcher mode.", "error", err)
    os.Exit(1)
}
if err := client.AddEntry(time.Now(), "service started", nil, nil); err != nil {
    log.Warn("Failed to add entry.", "error", err)
}
client.Close()
```

`Run` is also available for callers that want to manage the background
goroutine themselves; it blocks until `Close` is called.

The special label `__tenant_id__` is provided as Loki's `X-Scope-OrgID` header
and is omitted from the stream labels. The tenant ID may also be set via client
attribute `TenantID`. Single and buffered pushes use the same label and tenant
handling.

```go
endpoint := "https://loki.example.com/loki/loki/api/v1/push"
labels := model.LabelSet{"host": "sparrow.example.com"})
client, err := NewLokiPushClient(endpoint, labels)
if err != nil {
    return err
}
defer client.Close()

client.TenantID = "example.corp"

err = client.SendEntry(time.Now(), "service started", nil, nil)
```

## Contributing

Contributions are welcome! Please fork the repository and submit a pull
request. For major changes, open an issue first to discuss what you would like
to change.

Ensure that your code adheres to the existing style and includes appropriate tests.

## License

This project is licensed under the MIT License.
