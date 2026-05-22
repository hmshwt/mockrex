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
