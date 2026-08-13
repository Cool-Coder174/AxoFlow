.PHONY: build test race vet lint clean install run tui tidy verify doctor scan init-repo

BINARY := axoflow
BUILD_DIR := bin
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -ldflags "-s -w \
  -X github.com/axoflow/axoflow/cmd/axoflow/commands.Version=$(VERSION) \
  -X github.com/axoflow/axoflow/cmd/axoflow/commands.Commit=$(COMMIT) \
  -X github.com/axoflow/axoflow/cmd/axoflow/commands.BuildDate=$(BUILD_DATE)"

build:
	go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY) ./cmd/axoflow

install:
	go install $(LDFLAGS) ./cmd/axoflow

run:
	go run ./cmd/axoflow

tui:
	go run ./cmd/axoflow tui

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

verify:
	go mod verify

lint:
	golangci-lint run ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BUILD_DIR)

doctor:
	go run ./cmd/axoflow doctor

scan:
	go run ./cmd/axoflow scan

init-repo:
	go run ./cmd/axoflow init
