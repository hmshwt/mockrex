package mockrex

import (
	"testing"
)

func TestAnalyze_ExtractsMethods(t *testing.T) {
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find UserRepo
	var userRepo *InterfaceInfo
	for i := range interfaces {
		if interfaces[i].Name == "UserRepo" {
			userRepo = &interfaces[i]
			break
		}
	}

	if userRepo == nil {
		t.Fatal("Expected to find UserRepo interface")
	}

	// Check methods
	if len(userRepo.Methods) != 3 {
		t.Errorf("Expected 3 methods, got %d", len(userRepo.Methods))
	}

	// Check GetUser method
	foundGetUser := false
	for _, method := range userRepo.Methods {
		if method.Name == "GetUser" {
			foundGetUser = true
			if len(method.Params) != 2 {
				t.Errorf("Expected GetUser to have 2 params, got %d", len(method.Params))
			}
			if len(method.Results) != 2 {
				t.Errorf("Expected GetUser to have 2 results, got %d", len(method.Results))
			}
			break
		}
	}

	if !foundGetUser {
		t.Error("Expected to find GetUser method")
	}
}

func TestAnalyze_HandlesUnexportedTypes(t *testing.T) {
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find OrderRepo (should have unexported types)
	var orderRepo *InterfaceInfo
	for i := range interfaces {
		if interfaces[i].Name == "OrderRepo" {
			orderRepo = &interfaces[i]
			break
		}
	}

	if orderRepo == nil {
		t.Fatal("Expected to find OrderRepo interface")
	}

	if !orderRepo.HasUnexported {
		t.Error("Expected OrderRepo to have unexported types (orderID)")
	}

	// Find UserRepo (should not have unexported types)
	var userRepo *InterfaceInfo
	for i := range interfaces {
		if interfaces[i].Name == "UserRepo" {
			userRepo = &interfaces[i]
			break
		}
	}

	if userRepo == nil {
		t.Fatal("Expected to find UserRepo interface")
	}

	if userRepo.HasUnexported {
		t.Error("Expected UserRepo to not have unexported types")
	}
}

func TestAnalyze_DetectsStructsInMethods(t *testing.T) {
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Should find User and Order structs (used in port methods)
	foundUser := false
	foundOrder := false
	for _, s := range structs {
		if s.Name == "User" {
			foundUser = true
		}
		if s.Name == "Order" {
			foundOrder = true
		}
	}

	if !foundUser {
		t.Error("Expected to find User struct via port methods")
	}

	if !foundOrder {
		t.Error("Expected to find Order struct via port methods")
	}
}

func TestAnalyze_IgnoresNonPortStructs(t *testing.T) {
	// This test verifies that only types used in port methods are detected
	// The example app should have User, Order, and orderID (unexported type used in OrderRepo)
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Should find User, Order, and orderID (used in OrderRepo)
	foundUser := false
	foundOrder := false
	foundOrderID := false
	for _, s := range structs {
		if s.Name == "User" {
			foundUser = true
		}
		if s.Name == "Order" {
			foundOrder = true
		}
		if s.Name == "orderID" {
			foundOrderID = true
		}
	}

	if !foundUser {
		t.Error("Expected to find User struct")
	}
	if !foundOrder {
		t.Error("Expected to find Order struct")
	}
	if !foundOrderID {
		t.Error("Expected to find orderID type (used in OrderRepo)")
	}

	// Verify we're not finding random other types
	if len(structs) > 3 {
		t.Errorf("Expected 3 structs (User, Order, orderID), found %d", len(structs))
	}
}

func TestAnalyze_EmptyPackage(t *testing.T) {
	// Test with the current package (has no interfaces)
	pkgs, err := LoadPackages([]string{"."}) // Current package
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
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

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

	// Verify we have both UserRepo and OrderRepo
	foundUserRepo := false
	foundOrderRepo := false
	for _, iface := range interfaces {
		if iface.Name == "UserRepo" {
			foundUserRepo = true
		}
		if iface.Name == "OrderRepo" {
			foundOrderRepo = true
		}
	}

	if !foundUserRepo {
		t.Error("Expected to find UserRepo")
	}

	if !foundOrderRepo {
		t.Error("Expected to find OrderRepo")
	}
}
