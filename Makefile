-include .env
export

.PHONY: all build install test test-coverage lint clean run

BINARY_NAME=bin/play-store-mcp
CMD_PATH=./cmd/play-store-mcp

all: test build

build:
	@mkdir -p bin
	go build -v -o $(BINARY_NAME) $(CMD_PATH)

install: build
	@mkdir -p $(HOME)/dotfiles/.bin
	cp $(BINARY_NAME) $(HOME)/dotfiles/.bin/play-store-mcp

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
