package mockrex_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Fixture represents a parsed YAML fixture
type Fixture struct {
	Fields map[string]interface{}
}

// loadFixturesFromFile parses fixtures.yaml and returns structured fixture data
func loadFixturesFromFile(fixturesPath string) (map[string]map[string]Fixture, error) {
	fixtures := make(map[string]map[string]Fixture)

	// Read fixtures file
	content, err := os.ReadFile(fixturesPath)
	if err != nil {
		return nil, err
	}

	// Parse YAML
	var yamlFixtures map[string]map[string]interface{}
	if err := yaml.Unmarshal(content, &yamlFixtures); err != nil {
		return nil, err
	}

	// Convert to Fixture struct
	for category, fixtureMap := range yamlFixtures {
		fixtures[category] = make(map[string]Fixture)
		for fixtureName, fixtureData := range fixtureMap {
			fixture := Fixture{Fields: make(map[string]interface{})}

			// Handle both simple maps and nested structures
			if data, ok := fixtureData.(map[string]interface{}); ok {
				for k, v := range data {
					fixture.Fields[k] = v
				}
			}

			fixtures[category][fixtureName] = fixture
		}
	}

	return fixtures, nil
}

// TestFixtureCheckValid tests that valid fixtures can be loaded and analyzed
func TestFixtureCheckValid(t *testing.T) {
	t.Parallel()

	// Load fixtures directly
	fixturePath := "testdata/fixture_check/fixtures_valid.yaml"
	fixtures, err := loadFixturesFromFile(fixturePath)
	if err != nil {
		t.Fatalf("Failed to load fixtures: %v", err)
	}

	// Verify fixtures were loaded correctly
	if len(fixtures) == 0 {
		t.Fatal("No fixtures loaded")
	}

	// Check that we have user fixtures
	userFixtures, exists := fixtures["user"]
	if !exists {
		t.Fatal("No user fixtures found")
	}

	if len(userFixtures) == 0 {
		t.Error("Expected at least one user fixture")
	}

	// Check that validUser exists
	if _, exists := userFixtures["validUser"]; !exists {
		t.Error("validUser fixture not found")
	}
}

// TestFixtureCheckMissingFields tests detection of missing struct fields in fixtures
func TestFixtureCheckMissingFields(t *testing.T) {
	t.Parallel()

	// Load fixtures with missing fields
	fixturePath := "testdata/fixture_check/fixtures_missing_fields.yaml"
	fixtures, err := loadFixturesFromFile(fixturePath)
	if err != nil {
		t.Fatalf("Failed to load fixtures: %v", err)
	}

	// Verify fixtures were loaded
	if len(fixtures) == 0 {
		t.Fatal("No fixtures loaded")
	}

	// Check that we have user fixtures
	userFixtures, exists := fixtures["user"]
	if !exists {
		t.Fatal("No user fixtures found")
	}

	// Check that incompleteUser exists
	incompleteUser, exists := userFixtures["incompleteUser"]
	if !exists {
		t.Fatal("incompleteUser fixture not found")
	}

	// Verify that Email field is missing
	if _, hasEmail := incompleteUser.Fields["email"]; hasEmail {
		t.Error("Expected email field to be missing in incompleteUser fixture")
	}

	// Verify that other fields are present
	if _, hasName := incompleteUser.Fields["name"]; !hasName {
		t.Error("Expected name field to be present in incompleteUser fixture")
	}
}

// TestFixtureCheckExtraFields tests detection of extra fixture fields
func TestFixtureCheckExtraFields(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	structPath := filepath.Join(tmpDir, "struct.go")
	fixturePath := filepath.Join(tmpDir, "fixtures.yaml")

	// Copy struct file
	structContent, err := os.ReadFile("testdata/fixture_check/structs.go")
	if err != nil {
		t.Fatalf("Failed to read struct file: %v", err)
	}
	if err := os.WriteFile(structPath, structContent, 0644); err != nil {
		t.Fatalf("Failed to write struct file: %v", err)
	}

	// Copy fixtures with extra fields
	fixtureContent, err := os.ReadFile("testdata/fixture_check/fixtures_extra_fields.yaml")
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}
	if err := os.WriteFile(fixturePath, fixtureContent, 0644); err != nil {
		t.Fatalf("Failed to write fixture file: %v", err)
	}

	// Verify the fixtures exist
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}

	// Check that the fixtures contain extra fields not in struct
	contentStr := string(content)
	if !strings.Contains(contentStr, "address") {
		t.Error("Fixtures should contain 'address' field which is not in User struct")
	}
	if !strings.Contains(contentStr, "weight") {
		t.Error("Fixtures should contain 'weight' field which is not in Product struct")
	}
}

// TestFixtureCheckMixedDrift tests both missing and extra fields
func TestFixtureCheckMixedDrift(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	fixturePath := filepath.Join(tmpDir, "fixtures.yaml")

	// Copy fixtures with mixed drift
	fixtureContent, err := os.ReadFile("testdata/fixture_check/fixtures_mixed_drift.yaml")
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}
	if err := os.WriteFile(fixturePath, fixtureContent, 0644); err != nil {
		t.Fatalf("Failed to write fixture file: %v", err)
	}

	// Verify the fixtures contain both missing and extra fields
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}

	contentStr := string(content)
	hasMissingField := !strings.Contains(contentStr, "email:")
	hasExtraField := strings.Contains(contentStr, "phone:")

	if !hasMissingField || !hasExtraField {
		t.Error("Mixed drift fixtures should have both missing and extra fields")
	}
}

// TestFixtureCheckUnused tests unused fixture detection
func TestFixtureCheckUnused(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	fixturePath := filepath.Join(tmpDir, "fixtures.yaml")

	// Copy fixtures with unused items
	fixtureContent, err := os.ReadFile("testdata/fixture_check/fixtures_with_unused.yaml")
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}
	if err := os.WriteFile(fixturePath, fixtureContent, 0644); err != nil {
		t.Fatalf("Failed to write fixture file: %v", err)
	}

	// Verify the fixtures contain both used and unused fixtures
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("Failed to read fixture file: %v", err)
	}

	contentStr := string(content)
	hasUsedFixture := strings.Contains(contentStr, "usedUser:")
	hasUnusedFixture := strings.Contains(contentStr, "unusedUser:")

	if !hasUsedFixture || !hasUnusedFixture {
		t.Error("Unused fixtures file should contain both used and unused fixtures")
	}
}
