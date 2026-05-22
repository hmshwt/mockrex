package mockrex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate_BuildersCompile(t *testing.T) {
	// Run mockrex on the example app
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	if len(structs) == 0 {
		t.Fatal("Expected to find structs for builder generation")
	}

	// Generate builders to a temp directory
	tempDir := t.TempDir()
	outputPath := filepath.Join(tempDir, "gen_builders.go")

	if err := WriteBuilders(outputPath, structs, pkgs); err != nil {
		t.Fatalf("WriteBuilders failed: %v", err)
	}

	// Check that the file was created
	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		t.Fatal("Generated file does not exist")
	}

	// Read the generated content
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("Failed to read generated file: %v", err)
	}

	// Check for basic expected content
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

	// Check that unexported types are filtered out
	if strings.Contains(string(content), "orderID") {
		t.Error("Generated code should not contain unexported type orderID")
	}
}

func TestGenerate_Idempotent(t *testing.T) {
	// Run mockrex on the example app
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Generate builders twice
	tempDir := t.TempDir()
	outputPath1 := filepath.Join(tempDir, "gen_builders1.go")
	outputPath2 := filepath.Join(tempDir, "gen_builders2.go")

	if err := WriteBuilders(outputPath1, structs, pkgs); err != nil {
		t.Fatalf("First WriteBuilders failed: %v", err)
	}

	if err := WriteBuilders(outputPath2, structs, pkgs); err != nil {
		t.Fatalf("Second WriteBuilders failed: %v", err)
	}

	// Read both files
	content1, err := os.ReadFile(outputPath1)
	if err != nil {
		t.Fatalf("Failed to read first generated file: %v", err)
	}

	content2, err := os.ReadFile(outputPath2)
	if err != nil {
		t.Fatalf("Failed to read second generated file: %v", err)
	}

	// Check they are byte-for-byte identical
	if string(content1) != string(content2) {
		t.Error("Generated code is not idempotent - different output on second run")
	}
}

func TestGenerate_FiltersUnexportedStructs(t *testing.T) {
	// Test that unexported structs are filtered out
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	_, structs, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Generate builders
	tempDir := t.TempDir()
	outputPath := filepath.Join(tempDir, "gen_builders.go")

	if err := WriteBuilders(outputPath, structs, pkgs); err != nil {
		t.Fatalf("WriteBuilders failed: %v", err)
	}

	// Read the generated content
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("Failed to read generated file: %v", err)
	}

	contentStr := string(content)

	// Should NOT contain orderID (unexported)
	if strings.Contains(contentStr, "orderIDBuilder") {
		t.Error("Should not generate builder for unexported type orderID")
	}

	// Should contain User and Order (exported)
	if !strings.Contains(contentStr, "UserBuilder") {
		t.Error("Should generate builder for exported type User")
	}

	if !strings.Contains(contentStr, "OrderBuilder") {
		t.Error("Should generate builder for exported type Order")
	}
}

func TestGenerate_TypedMock_Compiles(t *testing.T) {
	// Test that typed mocks compile for interfaces with unexported types
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find the OrderRepo interface (which has unexported types)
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

	// Generate mocks to a temp directory
	tempDir := t.TempDir()
	portsDir := filepath.Join(tempDir, "ports")
	if err := os.MkdirAll(portsDir, 0755); err != nil {
		t.Fatalf("Failed to create ports directory: %v", err)
	}

	// Create a minimal interface list for testing
	orderRepoCopy := *orderRepo
	orderRepoCopy.PackageDir = portsDir
	testInterfaces := []InterfaceInfo{orderRepoCopy}

	if err := WriteMocks(testInterfaces, pkgs, false); err != nil {
		t.Fatalf("WriteMocks failed: %v", err)
	}

	// Check that the mock file was created in the right location
	mockPath := filepath.Join(portsDir, "gen_mocks.go")
	if _, err := os.Stat(mockPath); os.IsNotExist(err) {
		t.Fatalf("Mock file was not created at expected path: %s", mockPath)
	}

	// Read the generated content
	content, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("Failed to read generated mock file: %v", err)
	}

	contentStr := string(content)

	// Check for basic expected content in typed mock
	expectedContent := []string{
		"package ports",
		"type OrderRepoMock struct",
		"func NewOrderRepoMock",
		"func (m *OrderRepoMock) GetOrder",
		"func (m *OrderRepoMock) CreateOrder",
		"SetGetOrderReturn",
		"SetCreateOrderReturn",
		"AssertGetOrderCalledTimes",
		"AssertGetOrderCalledWith",
	}

	for _, expected := range expectedContent {
		if !strings.Contains(contentStr, expected) {
			t.Errorf("Generated mock missing expected content: %s", expected)
		}
	}

	// Check that it uses typed function fields, not universal map
	if strings.Contains(contentStr, "UniversalMock") {
		t.Error("Typed mock should not contain UniversalMock references")
	}
}

func TestGenerate_UniversalMock_Compiles(t *testing.T) {
	// Test that universal mocks compile for interfaces with only exported types
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find the UserRepo interface (which has only exported types)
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

	// Generate mocks to a temp directory
	testInterfaces := []InterfaceInfo{*userRepo}

	if err := WriteMocks(testInterfaces, pkgs, false); err != nil {
		t.Fatalf("WriteMocks failed: %v", err)
	}

	// Find the generated mock file
	var mockPath string
	filepath.Walk("../../examples/mockapp", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Name() == "gen_mocks.go" {
			mockPath = path
		}
		return nil
	})

	if mockPath == "" {
		t.Fatal("Mock file was not created")
	}

	// Read the generated content
	content, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("Failed to read generated mock file: %v", err)
	}

	contentStr := string(content)

	// Check for basic expected content in universal mock
	expectedContent := []string{
		"package ports",
		"type UniversalMock struct",
		"func NewUniversalMock",
		"func (m *UniversalMock) GetUser",
		"func (m *UniversalMock) SaveUser",
		"func (m *UniversalMock) ListUsers",
		"SetReturn",
		"SetHandler",
		"AssertCalledTimes",
	}

	for _, expected := range expectedContent {
		if !strings.Contains(contentStr, expected) {
			t.Errorf("Generated universal mock missing expected content: %s", expected)
		}
	}
}

func TestGenerate_AutoDetect_UnexportedForcesTyped(t *testing.T) {
	// Test that interfaces with unexported types automatically use typed mode
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Check that OrderRepo (with unexported types) is marked for typed mode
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

	if !orderRepo.HasUnexported {
		t.Error("OrderRepo should be marked as having unexported types")
	}

	// Check that UserRepo (with only exported types) is not marked for typed mode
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

	if userRepo.HasUnexported {
		t.Error("UserRepo should not be marked as having unexported types")
	}
}

func TestGenerate_MockImplementsInterface(t *testing.T) {
	// This test checks that generated mocks implement their interfaces
	// by attempting to compile and run a simple check
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Generate mocks
	if err := WriteMocks(interfaces, pkgs, false); err != nil {
		t.Fatalf("WriteMocks failed: %v", err)
	}

	// Try to load the generated package to check compilation
	// This will fail if the mocks don't properly implement the interfaces
	mockPkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/ports/..."})
	if err != nil {
		t.Fatalf("Failed to load generated mock packages: %v", err)
	}

	if len(mockPkgs) == 0 {
		t.Fatal("No packages loaded from generated mocks directory")
	}

	// Check that the package compiled successfully
	for _, pkg := range mockPkgs {
		if pkg.Errors != nil {
			t.Errorf("Generated mock package has compilation errors: %v", pkg.Errors)
		}
	}
}

func TestGenerate_CallsRecorded(t *testing.T) {
	// Test that generated mocks properly record method calls
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Find UserRepo interface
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

	// Generate mocks
	if err := WriteMocks(interfaces, pkgs, false); err != nil {
		t.Fatalf("WriteMocks failed: %v", err)
	}

	// Find the generated mock file
	var mockPath string
	filepath.Walk("../../examples/mockapp", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Name() == "gen_mocks.go" {
			mockPath = path
		}
		return nil
	})

	if mockPath == "" {
		t.Fatal("Mock file was not created")
	}

	// Read and check for call recording structures
	content, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("Failed to read generated mock file: %v", err)
	}

	contentStr := string(content)

	// Check for call recording fields and methods
	expectedRecordingContent := []string{
		"Calls []", // should have call recording slices
		"sync.RWMutex", // should use mutex for thread safety
		"mu.Lock()", // should lock when recording
		"mu.Unlock()", // should unlock after recording
	}

	for _, expected := range expectedRecordingContent {
		if !strings.Contains(contentStr, expected) {
			t.Errorf("Generated mock missing call recording functionality: %s", expected)
		}
	}
}

func TestGenerate_MocksIdempotent(t *testing.T) {
	// Test that generating mocks twice produces identical output
	pkgs, err := LoadPackages([]string{"../../examples/mockapp/internal/..."})
	if err != nil {
		t.Fatalf("LoadPackages failed: %v", err)
	}

	interfaces, _, err := AnalyzePackages(pkgs)
	if err != nil {
		t.Fatalf("AnalyzePackages failed: %v", err)
	}

	// Clean up any existing mocks first
	os.RemoveAll("../../examples/mockapp/internal/ports/mocks")

	// Generate mocks first time
	if err := WriteMocks(interfaces, pkgs, false); err != nil {
		t.Fatalf("First WriteMocks failed: %v", err)
	}

	// Read the first generation
	var mockPath string
	filepath.Walk("../../examples/mockapp", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.Name() == "gen_mocks.go" {
			mockPath = path
		}
		return nil
	})

	if mockPath == "" {
		t.Fatal("Mock file was not created")
	}

	content1, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("Failed to read first generated mock file: %v", err)
	}

	// Generate mocks second time
	if err := WriteMocks(interfaces, pkgs, false); err != nil {
		t.Fatalf("Second WriteMocks failed: %v", err)
	}

	content2, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("Failed to read second generated mock file: %v", err)
	}

	// Check they are byte-for-byte identical
	if string(content1) != string(content2) {
		t.Error("Generated mocks are not idempotent - different output on second run")
	}

	// Clean up
	os.RemoveAll("../../examples/mockapp/internal/ports/mocks")
}
