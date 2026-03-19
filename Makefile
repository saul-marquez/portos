# Makefile
BINARY   := portos
CMD      := ./cmd/portos
INSTALL  := $(HOME)/.local/bin

VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -ldflags "-X 'github.com/saul-marquez/portos/cmd/portos.version=$(VERSION)'"

.PHONY: build test install lint clean

build:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

test:
	go test ./internal/...
	go test -timeout 60s ./tests/integration/...

install: build
	install -m 0755 $(BINARY) $(INSTALL)/$(BINARY)

lint:
	go vet ./...

clean:
	rm -f $(BINARY)
