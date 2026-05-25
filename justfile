# justfile for mockrex - https://github.com/casey/just

default:
    @just --list

# Build the mockrex CLI binary
build:
    @go build -o build/mockrex ./cmd/mockrex

# Run mockrex in dry-run mode on the example app
run-example: build
    @just _setup-base mockapp-run
    @cd temp/mockapp-run && ../../build/mockrex -dry-run
    @rm -rf temp/mockapp-run

# Download and tidy Go dependencies
deps:
    @go mod download
    @go mod tidy

# Format code using `go fmt`
fmt:
    @go fmt ./...

# Run `golangci-lint` on all packages
lint:
    @golangci-lint run ./...

# Remove build artifacts and temporary files
clean:
    @rm -rf build/
    @rm -f coverage.out coverage.html
    @rm -rf temp/

# === TEST SETUP COMMANDS ===

# Base setup: copy example app to temp directory
_setup-base directory:
    @rm -rf temp/{{directory}}
    @mkdir -p temp/{{directory}}
    @cp -r examples/mockapp/* temp/{{directory}}/

# Set up a specific app in the temp directory (usage: just test-setup <dir>)
test-setup directory:
    @echo "Setting up temp/{{directory}} from example app..."
    @just _setup-base {{directory}}
    @cd temp/{{directory}}/test/builders && mv builders_test.go.disabled builders_test.go && mv fixtures_test.go.disabled fixtures_test.go
    @cd temp/{{directory}}/ports/typed && mv order_test.go.disabled order_test.go
    @cd temp/{{directory}} && ../../build/mockrex
    @echo "✅ Setup complete - temp/{{directory}} ready"

# Set up integration environment specifically in temp/mockapp-test
test-setup-integration:
    @just test-setup mockapp-test

# Clean the entire temp/ workspace and set up integration environment
test-setup-clean: clean test-setup-integration

# Test generated builders
test-builders:
    @go test ./examples/mockapp/test/builders/...

# Test fixtures (Phase 3)
test-fixtures:
    @cd examples/mockapp && go test ./test/builders/... -run TestLoadFixtures

# Test scenario runner integration on example app
test-runner-example:
    @go test ./examples/mockapp/usecases/...

# Test scenario runner in an isolated temporary directory
test-isolated:
    @rm -rf temp/mockapp
    @mkdir -p temp
    @cp -r examples/mockapp temp/mockapp
    @cd temp/mockapp && go test ./...

# Test all example app tests
test-example:
    @cd examples/mockapp && go test ./...

# Clean up integration test environment for fresh run
test-integration-clean:
    @echo "Cleaning up for fresh test run..."
    @rm -rf temp/mockapp-test
    @just test-integration

# === TEST EXECUTION COMMANDS ===

# Run unit and integration tests
test: build test-setup-integration
    @go test -v ./...

# Run unit tests only
test-unit:
    @go test -v ./...

# Set up and run integration tests
test-integration: test-setup-integration
    @go test -v ./temp/mockapp-test/...
    @echo "✅ Integration tests complete - temp/mockapp-test preserved for inspection"

# Generate and open HTML coverage report
test-coverage:
    @go test -v -coverprofile=coverage.out ./...
    @go tool cover -html=coverage.out -o coverage.html
    @echo "Coverage report generated: coverage.html"

# CI uses clean runs (no leftover state)
test-ci: test-integration-clean
