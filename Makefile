-include .env
export

.PHONY: all build test test-coverage lint clean run

BINARY_NAME=bin/play-store-mcp
CMD_PATH=./cmd/play-store-mcp

all: test build

build:
	@mkdir -p bin
	go build -v -o $(BINARY_NAME) $(CMD_PATH)

test:
	go test -v -race ./...

test-coverage:
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

tidy:
	go mod tidy

lint:
	go vet ./...

clean:
	rm -rf bin/ coverage.out coverage.html

run: build
	./$(BINARY_NAME)
