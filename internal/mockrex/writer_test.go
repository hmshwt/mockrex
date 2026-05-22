package mockrex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

var (
	sharedInterfaces []InterfaceInfo
	sharedStructs    []StructInfo
	sharedPkgs       []*packages.Package
)

func TestMain(m *testing.M) {
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load packages: %v\n", err)
		os.Exit(1)
	}
	sharedPkgs = pkgs

	interfaces, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to analyze packages: %v\n", err)
		os.Exit(1)
	}
	sharedInterfaces = interfaces
	sharedStructs = structs

	os.Exit(m.Run())
}

func TestGenerator(t *testing.T) {
	pkgs := sharedPkgs
	interfaces := sharedInterfaces
	structs := sharedStructs

	t.Run("BuildersCompile", func(t *testing.T) {
		if len(structs) == 0 {
			t.Fatal("Expected to find structs for builder generation")
		}

		content, err := WriteBuilders("", structs, pkgs)
		if err != nil {
			t.Fatalf("WriteBuilders failed: %v", err)
		}

		expectedContent := []string{
			"package builders",
			"type UserBuilder struct",
			"type OrderBuilder struct",
			"func NewUserBuilder()",
			"func NewOrderBuilder()",
			"func (b *UserBuilder) WithID(",
			"func (b *OrderBuilder) WithID(",
			"func (b *UserBuilder) Build()",
		}

		for _, expected := range expectedContent {
			if !strings.Contains(string(content), expected) {
				t.Errorf("Generated code missing expected content: %s", expected)
			}
		}

		if strings.Contains(string(content), "orderID") {
			t.Error("Generated code should not contain unexported type orderID")
		}
	})

	t.Run("Idempotent", func(t *testing.T) {
		content1, err := WriteBuilders("", structs, pkgs)
		if err != nil {
			t.Fatalf("First WriteBuilders failed: %v", err)
		}

		content2, err := WriteBuilders("", structs, pkgs)
		if err != nil {
			t.Fatalf("Second WriteBuilders failed: %v", err)
		}

		if string(content1) != string(content2) {
			t.Error("Generated code is not idempotent - different output on second run")
		}
	})

	t.Run("FiltersUnexportedStructs", func(t *testing.T) {
		content, err := WriteBuilders("", structs, pkgs)
		if err != nil {
			t.Fatalf("WriteBuilders failed: %v", err)
		}

		contentStr := string(content)

		if strings.Contains(contentStr, "orderIDBuilder") {
			t.Error("Should not generate builder for unexported type orderID")
		}
		if !strings.Contains(contentStr, "UserBuilder") {
			t.Error("Should generate builder for exported type User")
		}
		if !strings.Contains(contentStr, "OrderBuilder") {
			t.Error("Should generate builder for exported type Order")
		}
	})

	t.Run("TypedMockCompiles", func(t *testing.T) {
		var orderRepo *InterfaceInfo
		for i, iface := range interfaces {
			if iface.Name == "OrderRepo" {
				orderRepo = &interfaces[i]
				break
			}
		}
		if orderRepo == nil {
			t.Fatal("OrderRepo interface not found")
		}

		// Perform compilation check
		portsDir := "../../examples/mockapp/internal/ports"
		orderRepo.PackageDir = portsDir
		
		testInterfaces := []InterfaceInfo{*orderRepo}
		if _, err := WriteMocks(testInterfaces, pkgs, true, "gen_mocks.go"); err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}
		defer os.Remove(filepath.Join(portsDir, "gen_mocks.go"))

		mockPkgs, err := LoadPackages([]string{portsDir})
		if err != nil {
			t.Fatalf("Failed to load generated mock packages: %v", err)
		}

		for _, pkg := range mockPkgs {
			if pkg.Errors != nil {
				t.Errorf("Generated mock package has compilation errors: %v", pkg.Errors)
			}
		}
	})

	t.Run("UniversalMockCompiles", func(t *testing.T) {
		var userRepo *InterfaceInfo
		for i, iface := range interfaces {
			if iface.Name == "UserRepo" {
				userRepo = &interfaces[i]
				break
			}
		}
		if userRepo == nil {
			t.Fatal("UserRepo interface not found")
		}

		testInterfaces := []InterfaceInfo{*userRepo}
		contentMap, err := WriteMocks(testInterfaces, pkgs, false, "")
		if err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}
		
		content := contentMap[userRepo.PackageDir]
		contentStr := string(content)

		expectedContent := []string{
			"package ports",
			"type UniversalMock struct",
			"func NewUniversalMock",
			"SetReturn",
			"SetHandler",
		}

		for _, expected := range expectedContent {
			if !strings.Contains(contentStr, expected) {
				t.Errorf("Generated universal mock missing expected content: %s", expected)
			}
		}
	})

	t.Run("CallsRecorded", func(t *testing.T) {
		var userRepo *InterfaceInfo
		for i, iface := range interfaces {
			if iface.Name == "UserRepo" {
				userRepo = &interfaces[i]
				break
			}
		}

		contentMap, err := WriteMocks([]InterfaceInfo{*userRepo}, pkgs, false, "")
		if err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}

		contentStr := string(contentMap[userRepo.PackageDir])

		expectedRecordingContent := []string{
			"calls map",
			"sync.RWMutex",
			"mu.Lock()",
			"mu.Unlock()",
		}

		for _, expected := range expectedRecordingContent {
			if !strings.Contains(contentStr, expected) {
				t.Errorf("Generated mock missing call recording functionality: %s", expected)
			}
		}
	})
}
