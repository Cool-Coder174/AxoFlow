.PHONY: build test lint clean install run tidy

BINARY := axoflow
BUILD_DIR := bin
VERSION := 0.1.0
LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION)"

build:
	go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY) ./cmd/axoflow

install:
	go install $(LDFLAGS) ./cmd/axoflow

run:
	go run ./cmd/axoflow

tui:
	go run ./cmd/axoflow tui

test:
	go test ./... -v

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
