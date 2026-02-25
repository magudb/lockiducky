# Contributing to LockiDucky

Thank you for your interest in contributing to LockiDucky! This document provides guidelines and information for contributors.

## 🚀 Quick Start

### Prerequisites

- Go 1.22 or later
- Git
- Make (optional, for convenience)
- Docker (optional, for containerized development)

### Development Setup

1. **Fork and clone the repository**
   ```bash
   git clone https://github.com/your-username/lockiducky.git
   cd lockiducky
   ```

2. **Set up development environment**
   ```bash
   make setup-dev
   ```

3. **Install pre-commit hooks** (recommended)
   ```bash
   pip install pre-commit
   pre-commit install
   ```

4. **Build and test**
   ```bash
   make ci
   ```

## 📋 Development Workflow

### Code Style and Quality

We maintain high code quality standards:

- **Formatting**: Code must be formatted with `gofmt`
- **Linting**: All code must pass `golangci-lint`
- **Testing**: Maintain test coverage for new features
- **Documentation**: Update documentation for user-facing changes

### Available Make Targets

```bash
# Development
make build         # Build the binary
make test          # Run tests
make coverage      # Generate coverage report
make fmt           # Format code
make lint          # Run linter
make vet           # Run go vet
make ci            # Run full CI pipeline

# Development environment
make setup-dev     # Set up development tools
make run           # Build and run application
make run-daemon    # Run daemon with verbose logging
make run-config    # Launch configuration TUI

# Quality checks
make security      # Run security scan
make pre-commit    # Run pre-commit checks

# Release
make release-test  # Test release build
```

### Testing

#### Unit Tests
```bash
make test
```

#### Integration Tests
```bash
# Run with specific flags
go test -v -race -tags=integration ./...
```

#### Manual Testing
```bash
# Test basic functionality
make run-config

# Test daemon (requires Bluetooth)
make run-daemon
```

### Code Organization

```
lockiducky/
├── cmd/                    # CLI commands
├── internal/
│   ├── bluetooth/         # Bluetooth functionality
│   ├── config/           # Configuration management
│   ├── locker/           # Screen locking
│   ├── tui/              # Terminal UI
│   └── waybar/           # Waybar integration
├── configs/              # Configuration files
└── scripts/              # Utility scripts
```

## 🐛 Bug Reports

When reporting bugs, please include:

1. **Environment information**
   - Operating system and version
   - Go version (`go version`)
   - LockiDucky version (`lockiducky --version`)

2. **Steps to reproduce**
   - Clear, step-by-step instructions
   - Expected vs actual behavior

3. **Relevant logs**
   ```bash
   lockiducky daemon --verbose
   ```

4. **Configuration** (sanitized)
   - Remove any sensitive information

## ✨ Feature Requests

For feature requests:

1. **Check existing issues** first
2. **Describe the use case** clearly
3. **Explain the proposed solution**
4. **Consider implementation complexity**

## 🔄 Pull Request Process

### Before Submitting

1. **Create an issue** for discussion (for larger changes)
2. **Fork the repository** and create a feature branch
3. **Write tests** for new functionality
4. **Update documentation** as needed
5. **Run the full CI pipeline** locally

### PR Guidelines

1. **Clear title and description**
   - Use conventional commit format
   - Explain what and why, not just how

2. **Small, focused changes**
   - One feature/fix per PR
   - Keep PRs reviewable (< 400 lines when possible)

3. **Tests and documentation**
   - Include tests for new features
   - Update relevant documentation
   - Ensure CI passes

4. **Code quality**
   - Follow existing code style
   - Add appropriate comments
   - Handle errors properly

### Commit Convention

We use [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add iPhone device pairing
fix: resolve RSSI calculation bug
docs: update installation instructions
test: add Bluetooth scanner tests
refactor: simplify TUI navigation logic
style: format code with gofmt
ci: update GitHub Actions workflow
chore: update dependencies
```

### Review Process

1. **Automated checks** must pass
2. **Code review** by maintainers
3. **Testing** on target platforms
4. **Documentation review** (if applicable)

## 🏗️ Architecture Guidelines

### Design Principles

- **Modularity**: Keep components loosely coupled
- **Testability**: Write testable code with clear interfaces
- **Security**: Never compromise on security features
- **Performance**: Efficient resource usage
- **User Experience**: Prioritize usability

### Bluetooth Implementation

- Use `go-ble` library consistently
- Handle connection errors gracefully
- Implement proper RSSI smoothing
- Respect system Bluetooth policies

### TUI Development

- Use BubbleTea patterns consistently
- Maintain responsive interfaces
- Handle terminal resize events
- Provide helpful error messages

### Configuration Management

- Validate all configuration values
- Provide sensible defaults
- Support environment variable overrides
- Maintain backward compatibility

## 🔒 Security Considerations

- **Never log sensitive information**
- **Validate all user inputs**
- **Use secure defaults**
- **Handle authentication carefully**
- **Report security issues privately**

## 📚 Resources

- [Go Documentation](https://golang.org/doc/)
- [BubbleTea Tutorial](https://github.com/charmbracelet/bubbletea/tree/master/tutorials)
- [go-ble Documentation](https://github.com/go-ble/ble)
- [Conventional Commits](https://www.conventionalcommits.org/)

## 🤝 Community

- **Be respectful** and inclusive
- **Help others** learn and contribute
- **Share knowledge** and best practices
- **Celebrate successes** together

## ❓ Getting Help

- 📖 Check the [documentation](README.md)
- 🔍 Search [existing issues](https://github.com/user/lockiducky/issues)
- 💬 Ask questions in [discussions](https://github.com/user/lockiducky/discussions)
- 📧 Contact maintainers for security issues

---

Thank you for contributing to LockiDucky! 🦆