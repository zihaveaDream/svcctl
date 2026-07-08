GOOS ?= darwin
GOARCH ?= arm64

.PHONY: build test test-integration run clean fmt

build:
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build -o svcctl .

test:
	go test ./...

test-integration:
	go test -tags=integration ./...

run: build
	./svcctl

clean:
	rm -f svcctl

fmt:
	go fmt ./...
