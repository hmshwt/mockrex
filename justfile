# justfile for mockrex - https://github.com/casey/just

default:
    @just --list

# Build the mockrex CLI
build:
    @go build -o build/mockrex ./cmd/mockrex

# Run mockrex with dry-run on example app
run-example:
    @just build
    @cd examples/mockapp && ../../build/mockrex -packages ./internal/... -dry-run

# Run tests
test:
    @go test -v ./...

# Run tests with coverage
test-coverage:
    @go test -v -coverprofile=coverage.out ./...
    @go tool cover -html=coverage.out -o coverage.html

# Clean build artifacts
clean:
    @rm -rf build/
    @rm -f coverage.out coverage.html

# Install dependencies
deps:
    @go mod download
    @go mod tidy

# Format code
fmt:
    @go fmt ./...

# Run linter
lint:
    @golangci-lint run ./...

# Run mockrex on example app (no dry-run)
generate-example:
    @just build && ./build/mockrex -packages ./examples/mockapp/internal/...

# Generate builders for example app
generate-builders:
    @just build
    @cd examples/mockapp && ../../build/mockrex -packages ./internal/...

# Test generated builders
test-builders:
    @cd examples/mockapp && go test ./test/builders/...

# Test fixtures (Phase 3)
test-fixtures:
    @cd examples/mockapp && go test ./test/builders/... -run TestLoadFixtures

# Test all example app tests
test-example:
    @cd examples/mockapp && go test ./...
