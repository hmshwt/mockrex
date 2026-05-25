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
    @just build
    @cd examples/mockapp && ../../build/mockrex -packages ./...

# Generate builders for example app
generate-builders:
    @just build
    @cd examples/mockapp && ../../build/mockrex -packages ./...

# Test generated builders
test-builders:
    @go test ./examples/mockapp/test/builders/...

# Test scenario runner integration on example app
test-runner-example:
    @go test ./examples/mockapp/usecases/...

# Test scenario runner in an isolated temporary directory
test-isolated:
    @rm -rf temp/mockapp
    @mkdir -p temp
    @cp -r examples/mockapp temp/mockapp
    @cd temp/mockapp && go test ./...

# Test fixtures (Phase 3)
test-fixtures:
    @cd examples/mockapp && go test ./test/builders/... -run TestLoadFixtures

# Test all example app tests
test-example:
    @cd examples/mockapp && go test ./...

# Integration tests with isolated test environment
test-integration:
    @echo "Setting up isolated test environment..."
    @rm -rf temp/mockapp-test
    @mkdir -p temp/mockapp-test
    @cp -r examples/mockapp/* temp/mockapp-test/
    @cd temp/mockapp-test && ../../build/mockrex
    @echo "Running tests in isolated environment..."
    @cd temp/mockapp-test && go test ./... -v
    @echo "✅ Integration tests complete - temp directory preserved at temp/mockapp-test for inspection"

# Clean up integration test environment for fresh run
test-integration-clean:
    @echo "Cleaning up for fresh test run..."
    @rm -rf temp/mockapp-test
    @just test-integration

# CI uses clean runs (no leftover state)
test-ci: test-integration-clean
