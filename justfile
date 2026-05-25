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
    @rm -f coverage.out coverage.html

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

# === TEST SETUP COMMANDS ===

# Regenerate golden files in testdata/mockapp
test_setup_regen: build
    @cd testdata/mockapp && ../../build/mockrex
    @echo "✅ Golden files regenerated"

# Clean up test artifacts
test_setup_clean:
    @rm -f /tmp/test-output.txt coverage.out coverage.html
    @echo "✅ Test artifacts cleaned"

# === TEST RUN COMMANDS ===

# Run all tests with gotestsum (primary command)
test_run: build
    @{ gotestsum ./... 2>&1; cd testdata/mockapp && gotestsum ./... 2>&1; } | tee /tmp/test-output.txt && total=$(grep 'DONE' /tmp/test-output.txt | awk '{n=split($0,parts,/[, ]+/);count=parts[2];skipped=0;for(i=1;i<=n;i++){if(parts[i]=="skipped"){skipped=parts[i-1];}}sum+=count-skipped;}END{print sum}') && rm -f /tmp/test-output.txt && echo "" && echo "✅ Total: $total tests completed"

# Quick test run for development (faster, less output)
test_run_quick: build
    @go test ./... && cd testdata/mockapp && go test ./...
    @echo "✅ Quick test complete"

# Run unit tests only (root module)
test_run_unit:
    @go test ./...
    @echo "✅ Unit tests complete"

# Run integration tests only (testdata/mockapp)
test_run_integration:
    @cd testdata/mockapp && go test ./...
    @echo "✅ Integration tests complete"

# Generate coverage report
test_run_coverage:
    @go test -coverprofile=coverage.out ./...
    @go tool cover -html=coverage.out -o coverage.html
    @echo "✅ Coverage report: coverage.html"

# === TEST VERIFY COMMANDS ===

# Pre-commit verification: run tests + check drift
test_verify: build
    @just test_run
    @git diff --exit-code testdata/
    @echo "✅ Verified: OK to commit"

# Complete pre-commit check: regen + test + drift + lint + format
test_commit: build
    @echo "🔄 Running complete pre-commit check..."
    @just test_setup_regen
    @git diff --exit-code testdata/
    @just test_run
    @just lint
    @just fmt
    @echo "✅ Commit-ready: all checks passed"

# Full CI pipeline: regen + drift check + run all + coverage
test_ci: build
    @just test_setup_regen
    @git diff --exit-code testdata/
    @just test_run
    @just test_run_coverage
    @echo "✅ CI pipeline complete"
