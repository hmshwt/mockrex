# justfile for mockrex - https://github.com/casey/just

default:
    @just --list

# === BUILD & DEV COMMANDS ===

# Build the mockrex CLI binary
build:
    @go build -o build/mockrex ./cmd/mockrex

# Remove build artifacts and temporary files
clean:
    @rm -rf build/
    @rm -f coverage.out coverage.html /tmp/test-output.txt

# Download and tidy Go module dependencies
deps:
    @go mod download
    @go mod tidy

# Format all Go source files
fmt:
    @go fmt ./...

# Run golangci-lint for code quality checks
lint:
    @golangci-lint run ./...

# === TEST COMMANDS ===

# Regenerate golden files (run manually when you change the generator)
regen: build
    @cd testdata/mockapp && ../../build/mockrex
    @echo "✅ Golden files regenerated - commit these changes"

# Run all tests (primary development command)
test: build
    @{ gotestsum ./... 2>&1; cd testdata/mockapp && gotestsum ./... 2>&1; } | tee /tmp/test-output.txt && total=$(grep 'DONE' /tmp/test-output.txt | awk '{n=split($0,parts,/[, ]+/);count=parts[2];skipped=0;for(i=1;i<=n;i++){if(parts[i]=="skipped"){skipped=parts[i-1];}}sum+=count-skipped;}END{print sum}') && rm -f /tmp/test-output.txt && echo "" && echo "✅ Total: $total tests completed"

# Run unit tests only (root module - fast)
test-unit:
    @go test ./...
    @echo "✅ Unit tests complete"

# Run integration tests only (testdata/mockapp - slow)
test-integration:
    @cd testdata/mockapp && go test ./...
    @echo "✅ Integration tests complete"

# Generate coverage report
test-coverage:
    @go test -coverprofile=coverage.out ./...
    @go tool cover -html=coverage.out -o coverage.html
    @echo "✅ Coverage report: coverage.html"

# CI pipeline: tests + drift detection + lint + format
test-ci: build
    @echo "🔄 Running CI pipeline..."
    @just test
    @git diff --exit-code testdata/
    @just lint
    @just fmt
    @echo "✅ CI pipeline passed - no drift detected"

# Check fixture drift (non-destructive report mode)
check-fixtures: build
    @cd testdata/mockapp && ../../build/mockrex -f --fixtures-check
