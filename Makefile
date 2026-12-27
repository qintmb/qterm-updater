BINARY  := qterm-updater
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build install install-release update test clean

build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BINARY) ./cmd/qterm-updater

install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BINARY) $(PREFIX)/bin/$(BINARY)
	@echo "installed $(PREFIX)/bin/$(BINARY) ($(VERSION))"
install-release:
	curl -fsSL https://raw.githubusercontent.com/qintmb/qterm-updater/main/install.sh | sh
update:
	$(BINARY) --self-update

test:
	go build ./...
	go vet ./...
	go test ./...

clean:
	rm -f $(BINARY)
