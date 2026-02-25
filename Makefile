# LockiDucky Makefile

# Build variables
BINARY_NAME=lockiducky
BUILD_DIR=build
INSTALL_PATH=/usr/local/bin
CONFIG_DIR=~/.config/lockiducky

# Go variables
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod
GOFMT=$(GOCMD) fmt
GOVET=$(GOCMD) vet

# Git variables
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT=$(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE=$(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)"

# Linting
GOLANGCI_LINT_VERSION=v1.55.2
GOLANGCI_LINT=golangci-lint

.PHONY: all build clean test install uninstall deps tidy fmt lint vet ci setup help
.PHONY: build-all run setup-dev coverage security pre-commit release-test

# Default target
all: build

# Build the binary
build:
	@echo "Building $(BINARY_NAME) $(VERSION)..."
	@mkdir -p $(BUILD_DIR)
	$(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) .
	@echo "Built $(BINARY_NAME) in $(BUILD_DIR)/"
	@echo ""
	@echo "Run 'sudo setcap cap_net_raw+ep $(BUILD_DIR)/$(BINARY_NAME)' for L2CAP ping support."

# Clean build artifacts
clean:
	@echo "Cleaning build artifacts..."
	$(GOCLEAN)
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html
	@echo "Clean complete"

# Run tests
test:
	@echo "Running tests..."
	$(GOTEST) -v -race -coverprofile=coverage.out ./...

# Test with coverage report
coverage: test
	@echo "Generating coverage report..."
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"
q
# Install to system
install: build
	@echo "Installing $(BINARY_NAME) to $(INSTALL_PATH)..."
	sudo cp $(BUILD_DIR)/$(BINARY_NAME) $(INSTALL_PATH)/
	sudo chmod +x $(INSTALL_PATH)/$(BINARY_NAME)
	sudo setcap cap_net_raw+ep $(INSTALL_PATH)/$(BINARY_NAME)
	@echo "Creating config directory..."
	@mkdir -p $(CONFIG_DIR)
	@if [ ! -f $(CONFIG_DIR)/config.yaml ]; then \
		cp configs/default.yaml $(CONFIG_DIR)/config.yaml; \
		echo "Default configuration installed to $(CONFIG_DIR)/config.yaml"; \
	fi
	@echo "Installation complete"
	@echo ""
	@echo "$(BINARY_NAME) installed with CAP_NET_RAW for L2CAP ping."

# Uninstall from system
uninstall:
	@echo "Removing $(BINARY_NAME) from $(INSTALL_PATH)..."
	sudo rm -f $(INSTALL_PATH)/$(BINARY_NAME)
	@echo "Note: Configuration files in $(CONFIG_DIR) are preserved"
	@echo "Uninstallation complete"


# Download dependencies
deps:
	@echo "Downloading dependencies..."
	$(GOGET) ./...

# Tidy up go.mod
tidy:
	@echo "Tidying go.mod..."
	$(GOMOD) tidy

# Format code
fmt:
	@echo "Formatting code..."
	$(GOFMT) ./...

# Lint code
lint:
	@echo "Running linter..."
	@if ! command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		echo "Installing golangci-lint $(GOLANGCI_LINT_VERSION)..."; \
		curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(shell go env GOPATH)/bin $(GOLANGCI_LINT_VERSION); \
	fi
	$(GOLANGCI_LINT) run

# Vet code
vet:
	@echo "Vetting code..."
	$(GOVET) ./...

# Security scan
security:
	@echo "Running security scan..."
	@if ! command -v gosec >/dev/null 2>&1; then \
		echo "Installing gosec..."; \
		$(GOGET) github.com/securecodewarrior/gosec/v2/cmd/gosec@latest; \
	fi
	gosec ./...

# CI pipeline (format, lint, vet, test, build)
ci: fmt lint vet test build
	@echo "CI pipeline completed successfully"

# Setup development environment
setup-dev: deps
	@echo "Setting up development environment..."
	@mkdir -p $(BUILD_DIR)
	@echo "Installing development tools..."
	@if ! command -v $(GOLANGCI_LINT) >/dev/null 2>&1; then \
		curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(shell go env GOPATH)/bin $(GOLANGCI_LINT_VERSION); \
	fi
	@if ! command -v gosec >/dev/null 2>&1; then \
		$(GOGET) github.com/securecodewarrior/gosec/v2/cmd/gosec@latest; \
	fi
	@if ! command -v goreleaser >/dev/null 2>&1; then \
		echo "Installing goreleaser..."; \
		$(GOGET) github.com/goreleaser/goreleaser@latest; \
	fi
	@echo "Development environment ready"

# Build for multiple platforms
build-all:
	@echo "Building for multiple platforms..."
	@mkdir -p $(BUILD_DIR)
	@echo "Building for Linux amd64..."
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 .
	@echo "Building for Linux arm64..."
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 .
	@echo "Building for macOS amd64..."
	GOOS=darwin GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-amd64 .
	@echo "Building for macOS arm64..."
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 .
	@echo "Building for Windows amd64..."
	GOOS=windows GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe .
	@echo "Multi-platform build complete"

# Run the application in development mode
run: build
	@echo "Running $(BINARY_NAME)..."
	./$(BUILD_DIR)/$(BINARY_NAME)

# Run daemon in development mode
run-daemon: build
	@echo "Running $(BINARY_NAME) daemon in verbose mode..."
	./$(BUILD_DIR)/$(BINARY_NAME) daemon --verbose

# Test configuration TUI
run-config: build
	@echo "Running $(BINARY_NAME) configuration TUI..."
	./$(BUILD_DIR)/$(BINARY_NAME) config

# Pre-commit checks
pre-commit: fmt lint vet test
	@echo "Pre-commit checks passed"

# Test release build (without publishing)
release-test:
	@echo "Testing release build..."
	@if ! command -v goreleaser >/dev/null 2>&1; then \
		echo "Please install goreleaser first: make setup-dev"; \
		exit 1; \
	fi
	goreleaser release --snapshot --clean

# Setup systemd service
setup-service: install
	@echo "Setting up systemd service..."
	@mkdir -p ~/.config/systemd/user
	@echo "[Unit]" > ~/.config/systemd/user/lockiducky.service
	@echo "Description=LockiDucky Bluetooth proximity screen locker" >> ~/.config/systemd/user/lockiducky.service
	@echo "After=bluetooth.service" >> ~/.config/systemd/user/lockiducky.service
	@echo "" >> ~/.config/systemd/user/lockiducky.service
	@echo "[Service]" >> ~/.config/systemd/user/lockiducky.service
	@echo "Type=simple" >> ~/.config/systemd/user/lockiducky.service
	@echo "ExecStart=$(INSTALL_PATH)/$(BINARY_NAME) daemon --verbose" >> ~/.config/systemd/user/lockiducky.service
	@echo "Restart=always" >> ~/.config/systemd/user/lockiducky.service
	@echo "RestartSec=5" >> ~/.config/systemd/user/lockiducky.service
	@echo "Environment=HOME=$(HOME)" >> ~/.config/systemd/user/lockiducky.service
	@echo "" >> ~/.config/systemd/user/lockiducky.service
	@echo "[Install]" >> ~/.config/systemd/user/lockiducky.service
	@echo "WantedBy=default.target" >> ~/.config/systemd/user/lockiducky.service
	systemctl --user daemon-reload
	@echo "Systemd service installed. Use:"
	@echo "  systemctl --user enable lockiducky.service  # Enable auto-start"
	@echo "  systemctl --user start lockiducky.service   # Start now"
	@echo "  systemctl --user status lockiducky.service  # Check status"

# Display help
help:
	@echo "LockiDucky Makefile Commands:"
	@echo ""
	@echo "Building:"
	@echo "  build       - Build the binary"
	@echo "  build-all   - Build for multiple platforms"
	@echo "  clean       - Clean build artifacts"
	@echo ""
	@echo "Testing & Quality:"
	@echo "  test        - Run tests"
	@echo "  coverage    - Run tests with coverage report"
	@echo "  fmt         - Format code"
	@echo "  lint        - Run linter"
	@echo "  vet         - Run go vet"
	@echo "  security    - Run security scan"
	@echo "  ci          - Run full CI pipeline"
	@echo "  pre-commit  - Run pre-commit checks"
	@echo ""
	@echo "Dependencies:"
	@echo "  deps        - Download dependencies"
	@echo "  tidy        - Tidy go.mod file"
	@echo ""
	@echo "Installation:"
	@echo "  install     - Install to system (/usr/local/bin)"
	@echo "  uninstall   - Remove from system"
	@echo "  setup-service - Setup systemd service"
	@echo ""
	@echo "Development:"
	@echo "  setup-dev   - Setup development environment"
	@echo "  run         - Build and run the application"
	@echo "  run-daemon  - Build and run daemon in verbose mode"
	@echo "  run-config  - Build and run configuration TUI"
	@echo ""
	@echo "Release:"
	@echo "  release-test - Test release build (without publishing)"
	@echo ""
	@echo "Help:"
	@echo "  help        - Show this help message"