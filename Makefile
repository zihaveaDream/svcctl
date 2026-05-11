.PHONY: build test test-integration run clean fmt

build:
	go build -o svcctl .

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
