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

	// Find the ports package
	var portsPkg *packages.Package
	for _, pkg := range pkgs {
		if pkg.Name == "typed" {
			portsPkg = pkg
			break
		}
	}

	if portsPkg == nil {
		t.Fatal("Expected to find typed package")
	}
}

func TestLoadPackages_HandlesErrors(t *testing.T) {
	// Test with invalid pattern
	_, err := LoadPackages([]string{"./nonexistent/package/..."})
	if err == nil {
		t.Fatal("Expected error for invalid package pattern")
	}
}
