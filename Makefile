.PHONY: all
all: fmt lint test

.PHONY: fmt
fmt:
	gofmt -l .

.PHONY: lint
lint:
	golangci-lint run

.PHONY: test
test:
	go test -failfast -count=1 -v ./internal/... ./pkg/...

.PHONY: coverage
coverage:
	go test -failfast -count=1 -coverprofile=coverage.out ./internal/... ./pkg/...
	which gocover-ui && gocover-ui

.PHONY: build
build:
	goreleaser build --clean --snapshot --single-target

.PHONY: clean
clean:
	rm -rf dist
	rm -rf coverage.out coverage
