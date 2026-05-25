package mockrex

import (
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestLoadPackages_FindsInterfaces(t *testing.T) {
	// Test with the example app - use shared fixture for better performance
	pkgs := loadMockappPackages(t)

	if len(pkgs) == 0 {
		t.Fatal("Expected to find at least one package")
	}

	// Find the simple_interface package
	var simplePkg *packages.Package
	for _, pkg := range pkgs {
		if pkg.Name == "simple" {
			simplePkg = pkg
			break
		}
	}

	if simplePkg == nil {
		t.Fatal("Expected to find simple package")
	}
}

func TestLoadPackages_HandlesErrors(t *testing.T) {
	// Test with invalid pattern
	_, err := LoadPackages([]string{"./nonexistent/package/..."})
	if err == nil {
		t.Fatal("Expected error for invalid package pattern")
	}
}
