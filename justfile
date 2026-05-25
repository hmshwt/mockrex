# justfile for mockrex - https://github.com/casey/just

default:
    @just --list

# Build the mockrex CLI binary
build:
    @go build -o build/mockrex ./cmd/mockrex

# Run mockrex against the testdata app (developer workflow)
regen-testdata: build
    @cd testdata/mockapp && ../../build/mockrex
    @echo "✅ Generated files updated in testdata/mockapp"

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

# === TEST COMMANDS ===

# Run all tests with gotestsum (use this before commits)
test-verify: build
    @gotestsum --format standard-verbose ./... && cd testdata/mockapp && gotestsum --format standard-verbose ./...

# Run integration tests only (testdata module)
test-integration:
    @cd testdata/mockapp && go test ./...
    @echo "✅ Integration tests complete"

# Verify generated files haven't drifted
test-golden: build
    @go test ./internal/mockrex/... -run TestGenerator
    @echo "✅ Golden file tests complete"

# CI verification: regen and check no drift
test-ci: build
    @just regen-testdata
    @git diff --exit-code testdata/
    @just test-verify
    @echo "✅ CI tests complete - no drift detected"

# Generate coverage report
test-coverage:
    @go test -coverprofile=coverage.out ./...
    @go tool cover -html=coverage.out -o coverage.html
    @echo "Coverage report generated: coverage.html"
