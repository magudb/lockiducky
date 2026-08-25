BINARY      := lockiducky
BUILD_DIR   := build
PREFIX      ?= /usr/local
BINDIR      := $(PREFIX)/bin
UNIT_DIR    := $(HOME)/.config/systemd/user

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: help build test check fmt vet clean install uninstall service dist

help: ## Show this help
	@grep -hE '^[a-z-]+:.*##' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

build: ## Build ./build/lockiducky
	@mkdir -p $(BUILD_DIR)
	go build -ldflags '$(LDFLAGS)' -o $(BUILD_DIR)/$(BINARY) .

test: ## Run the tests with the race detector
	go test -race ./...

fmt: ## Format the code
	gofmt -s -w .

vet: ## Run go vet
	go vet ./...

check: ## Everything CI runs
	@test -z "$$(gofmt -s -l .)" || { echo 'Run "make fmt". Unformatted:'; gofmt -s -l .; exit 1; }
	go vet ./...
	go test -race ./...
	go build ./...

clean: ## Remove build output
	rm -rf $(BUILD_DIR) dist coverage.out coverage.html

install: build ## Install to $(BINDIR) and grant CAP_NET_RAW
	sudo install -Dm755 $(BUILD_DIR)/$(BINARY) $(BINDIR)/$(BINARY)
	sudo setcap cap_net_raw+ep $(BINDIR)/$(BINARY)
	@echo
	@echo "Installed $(BINDIR)/$(BINARY) with CAP_NET_RAW."
	@echo "Next: lockiducky init"

uninstall: ## Remove the binary and the user service
	sudo rm -f $(BINDIR)/$(BINARY)
	-systemctl --user disable --now $(BINARY).service 2>/dev/null
	rm -f $(UNIT_DIR)/$(BINARY).service
	systemctl --user daemon-reload
	@echo "Removed. Your config in ~/.config/lockiducky was left alone."

service: install ## Install and enable the systemd user service
	@mkdir -p $(UNIT_DIR)
	sed 's|/usr/local/bin/lockiducky|$(BINDIR)/$(BINARY)|' \
		packaging/$(BINARY).service > $(UNIT_DIR)/$(BINARY).service
	systemctl --user daemon-reload
	systemctl --user enable --now $(BINARY).service
	@echo "Service enabled. Follow it with: journalctl --user -u $(BINARY) -f"

dist: ## Build a release snapshot with goreleaser
	goreleaser release --snapshot --clean
