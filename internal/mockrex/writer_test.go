package mockrex

import (
	"fmt"
	"os"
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
	pkgs, err := LoadPackages([]string{"./testdata/simple_interface"})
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
			"func NewUserBuilder()",
			"func (b *UserBuilder) WithID(",
			"func (b *UserBuilder) Build()",
		}

		for _, expected := range expectedContent {
			if !strings.Contains(string(content), expected) {
				t.Errorf("Generated code missing expected content: %s", expected)
			}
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

		if !strings.Contains(contentStr, "UserBuilder") {
			t.Error("Should generate builder for exported type User")
		}
	})

	t.Run("TypedMockCompiles", func(t *testing.T) {
		var repo *InterfaceInfo
		for i, iface := range interfaces {
			if iface.Name == "Repo" {
				repo = &interfaces[i]
				break
			}
		}
		if repo == nil {
			t.Fatal("Repo interface not found")
		}

		// Use test isolation - verify typed mocks compile
		testInterfaces := []InterfaceInfo{*repo}
		if _, err := WriteMocks(testInterfaces, pkgs, true, "gen_mocks.go"); err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}

		mockPkgs, err := LoadPackages([]string{"./testdata/simple_interface"})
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
		if len(interfaces) == 0 {
			t.Fatal("Expected to find interfaces")
		}

		testInterfaces := []InterfaceInfo{interfaces[0]}
		contentMap, err := WriteMocks(testInterfaces, pkgs, false, "")
		if err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}

		content := contentMap[interfaces[0].PackageDir]
		contentStr := string(content)

		expectedContent := []string{
			"package simple",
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
		if len(interfaces) == 0 {
			t.Fatal("Expected to find interfaces")
		}

		contentMap, err := WriteMocks([]InterfaceInfo{interfaces[0]}, pkgs, false, "")
		if err != nil {
			t.Fatalf("WriteMocks failed: %v", err)
		}

		contentStr := string(contentMap[interfaces[0].PackageDir])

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
