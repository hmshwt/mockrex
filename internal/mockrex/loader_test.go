package mockrex

import (
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestLoadPackages_FindsInterfaces(t *testing.T) {
	// Test with the example app - use path relative to repo root
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	if len(pkgs) == 0 {
		t.Fatal("Expected to find at least one package")
	}

	// Find the ports package
	var portsPkg *packages.Package
	for _, pkg := range pkgs {
		if pkg.Name == "ports" {
			portsPkg = pkg
			break
		}
	}

	if portsPkg == nil {
		t.Fatal("Expected to find ports package")
	}
}

func TestLoadPackages_HandlesErrors(t *testing.T) {
	// Test with invalid pattern
	_, err := LoadPackages([]string{"./nonexistent/package/..."})
	if err == nil {
		t.Fatal("Expected error for invalid package pattern")
	}
}
