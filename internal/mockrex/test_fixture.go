package mockrex

import (
	"sync"
	"testing"

	"golang.org/x/tools/go/packages"
)

// testFixture provides shared package data across tests to avoid redundant loading
// This can reduce test time from ~12 seconds to 2-3 seconds by loading packages once
var testFixture struct {
	once        sync.Once
	mockappPkgs []*packages.Package
	mockappErr  error
}

// loadMockappPackages loads simple test fixtures for fast unit tests
// Uses small, focused fixtures instead of the full testdata/mockapp to avoid module loading issues
func loadMockappPackages(t *testing.T) []*packages.Package {
	t.Helper()

	testFixture.once.Do(func() {
		testFixture.mockappPkgs, testFixture.mockappErr = LoadPackages([]string{
			"./testdata/simple_interface",
			"./testdata/generic_interface",
		})
	})

	if testFixture.mockappErr != nil {
		t.Fatalf("Failed to load test packages: %v", testFixture.mockappErr)
	}

	return testFixture.mockappPkgs
}

// resetFixture allows explicit cache reset
// Useful for benchmarks that want to measure cold-start performance
func resetFixture() {
	testFixture.once = sync.Once{}
	testFixture.mockappPkgs = nil
	testFixture.mockappErr = nil
}
