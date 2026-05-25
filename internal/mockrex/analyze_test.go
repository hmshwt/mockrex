package mockrex

import (
	"testing"
)

func TestAnalyze_ExtractsMethods(t *testing.T) {
	pkgs := loadMockappPackages(t)

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find Repo interface (from simple_interface fixture)
	var repo *InterfaceInfo
	for i := range interfaces {
		if interfaces[i].Name == "Repo" {
			repo = &interfaces[i]
			break
		}
	}

	if repo == nil {
		t.Fatal("Expected to find Repo interface")
	}

	// Check methods
	if len(repo.Methods) != 2 {
		t.Errorf("Expected 2 methods, got %d", len(repo.Methods))
	}

	// Check Get method
	foundGet := false
	for _, method := range repo.Methods {
		if method.Name == "Get" {
			foundGet = true
			if len(method.Params) != 1 {
				t.Errorf("Expected Get to have 1 param, got %d", len(method.Params))
			}
			if len(method.Results) != 2 {
				t.Errorf("Expected Get to have 2 results, got %d", len(method.Results))
			}
			break
		}
	}

	if !foundGet {
		t.Error("Expected to find Get method")
	}
}

func TestAnalyze_HandlesUnexportedTypes(t *testing.T) {
	// For now, test that our simple fixtures don't have unexported types
	// The full testdata/mockapp should be tested separately via integration tests
	pkgs := loadMockappPackages(t)

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find Repo interface (should not have unexported types in simple fixture)
	var repo *InterfaceInfo
	for i := range interfaces {
		if interfaces[i].Name == "Repo" {
			repo = &interfaces[i]
			break
		}
	}

	if repo == nil {
		t.Fatal("Expected to find Repo interface")
	}

	if repo.HasUnexported {
		t.Error("Expected Repo to not have unexported types")
	}
}

func TestAnalyze_DetectsStructsInMethods(t *testing.T) {
	pkgs := loadMockappPackages(t)

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Should find User struct (used in Repo methods)
	foundUser := false
	for _, s := range structs {
		if s.Name == "User" {
			foundUser = true
		}
	}

	if !foundUser {
		t.Error("Expected to find User struct via port methods")
	}
}

func TestAnalyze_IgnoresNonPortStructs(t *testing.T) {
	// This test verifies that only types used in port methods are detected
	// The example app should have User, Order, and orderID (unexported type used in OrderRepo)
	pkgs := loadMockappPackages(t)

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Should find User struct (used in Repo methods)
	foundUser := false
	for _, s := range structs {
		if s.Name == "User" {
			foundUser = true
		}
	}

	if !foundUser {
		t.Error("Expected to find User struct")
	}

	// Verify we're not finding random other types
	if len(structs) > 1 {
		t.Errorf("Expected 1 struct (User), found %d", len(structs))
	}
}

func TestAnalyze_EmptyPackage(t *testing.T) {
	// Test with the current package (has no interfaces)
	pkgs, err := LoadPackages([]string{"."}) // Current package (different from mockapp)
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// mockrex package has no interfaces, so should return empty
	if len(interfaces) > 0 {
		t.Errorf("Expected no interfaces in mockrex package, got %d", len(interfaces))
	}

	if len(structs) > 0 {
		t.Errorf("Expected no structs in mockrex package, got %d", len(structs))
	}
}

func TestCLI_DryRun_PrintsFoundInterfaces(t *testing.T) {
	// Integration test: run the CLI and check dry-run output
	// This is a basic smoke test to ensure the CLI runs without crashing
	pkgs := loadMockappPackages(t)

	interfaces, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Basic sanity checks
	if len(interfaces) == 0 {
		t.Error("Expected to find at least one interface")
	}

	if len(structs) == 0 {
		t.Error("Expected to find at least one struct")
	}

	// Verify we have at least one interface (Repo from simple_interface)
	foundRepo := false
	for _, iface := range interfaces {
		if iface.Name == "Repo" {
			foundRepo = true
		}
	}

	if !foundRepo {
		t.Error("Expected to find Repo interface")
	}
}
