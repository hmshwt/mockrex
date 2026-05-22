package builders

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hmshwt/mockrex/examples/mockapp/internal/entity"
)

func TestLoadFixtures_PopulatesRegistry(t *testing.T) {
	// Create a temporary fixtures file
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	fixturesContent := `
user:
  testUser:
    id: "user-123"
    name: "Test User"
    role: "member"
    active: true
`

	if err := os.WriteFile(fixturesPath, []byte(fixturesContent), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	// Load fixtures
	if err := LoadFixtures(fixturesPath); err != nil {
		t.Fatalf("LoadFixtures failed: %v", err)
	}

	// Verify the fixture was loaded
	user, err := ResolveUser("user.testUser")
	if err != nil {
		t.Fatalf("ResolveUser failed: %v", err)
	}

	if user.ID != "user-123" {
		t.Errorf("Expected ID 'user-123', got '%s'", user.ID)
	}
	if user.Name != "Test User" {
		t.Errorf("Expected Name 'Test User', got '%s'", user.Name)
	}
	if user.Role != "member" {
		t.Errorf("Expected Role 'member', got '%s'", user.Role)
	}
	if user.Active != true {
		t.Errorf("Expected Active true, got %v", user.Active)
	}
}

func TestLoadFixtures_NilSentinel_RegistersAsNil(t *testing.T) {
	// Create a temporary fixtures file with nil sentinel
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	fixturesContent := `
user:
  notFound:    # nil sentinel - no fields
`

	if err := os.WriteFile(fixturesPath, []byte(fixturesContent), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	// Load fixtures
	if err := LoadFixtures(fixturesPath); err != nil {
		t.Fatalf("LoadFixtures failed: %v", err)
	}

	// Verify the nil sentinel was registered
	user, err := ResolveUser("user.notFound")
	if err != nil {
		t.Fatalf("ResolveUser failed: %v", err)
	}

	if user != nil {
		t.Error("Expected nil for notFound sentinel, got non-nil user")
	}
}

func TestLoadFixtures_MissingFile_ReturnsDescriptiveError(t *testing.T) {
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "nonexistent.yaml")

	err := LoadFixtures(fixturesPath)
	if err == nil {
		t.Fatal("Expected error for missing file, got nil")
	}

	// Check that error mentions the file path and missing/reading error
	errMsg := err.Error()
	if !containsString(errMsg, "cannot read") && !containsString(errMsg, "no such file") {
		t.Errorf("Expected file read error, got: %v", err)
	}
	if !containsString(errMsg, "nonexistent.yaml") {
		t.Errorf("Expected error to mention file path, got: %v", err)
	}
}

func TestLoadFixtures_InvalidYAML_ReturnsDescriptiveError(t *testing.T) {
	// Create a file with invalid YAML
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	invalidYAML := `
user:
  testUser:
    id: "user-123"
    name: [invalid yaml structure
`

	if err := os.WriteFile(fixturesPath, []byte(invalidYAML), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	err := LoadFixtures(fixturesPath)
	if err == nil {
		t.Fatal("Expected error for invalid YAML, got nil")
	}

	if !containsString(err.Error(), "invalid YAML") {
		t.Errorf("Expected 'invalid YAML' in error message, got: %v", err)
	}
}

func TestLoadFixtures_UnknownCategory_ReturnsDescriptiveError(t *testing.T) {
	// Create a fixtures file with unknown category
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	fixturesContent := `
unknown_category:
  testItem:
    id: "123"
`

	if err := os.WriteFile(fixturesPath, []byte(fixturesContent), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	err := LoadFixtures(fixturesPath)
	if err == nil {
		t.Fatal("Expected error for unknown category, got nil")
	}

	if !containsString(err.Error(), "unknown fixture category") {
		t.Errorf("Expected 'unknown fixture category' in error message, got: %v", err)
	}
}

func TestResolve_FreshCopyEachTime(t *testing.T) {
	// Create a temporary fixtures file
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	fixturesContent := `
user:
  testUser:
    id: "user-123"
    name: "Test User"
    role: "member"
    active: true
`

	if err := os.WriteFile(fixturesPath, []byte(fixturesContent), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	// Load fixtures
	if err := LoadFixtures(fixturesPath); err != nil {
		t.Fatalf("LoadFixtures failed: %v", err)
	}

	// Resolve twice
	user1, err := ResolveUser("user.testUser")
	if err != nil {
		t.Fatalf("First ResolveUser failed: %v", err)
	}

	user2, err := ResolveUser("user.testUser")
	if err != nil {
		t.Fatalf("Second ResolveUser failed: %v", err)
	}

	// Verify they are different pointers
	if user1 == user2 {
		t.Error("Expected different pointers from ResolveUser calls")
	}

	// Verify modifying one doesn't affect the other
	user1.Name = "Modified"
	if user2.Name == "Modified" {
		t.Error("Modifying one resolved user should not affect another")
	}
}

func TestResolve_UnknownRef_ReturnsDescriptiveError(t *testing.T) {
	// Create a temporary fixtures file
	tempDir := t.TempDir()
	fixturesPath := filepath.Join(tempDir, "fixtures.yaml")

	fixturesContent := `
user:
  testUser:
    id: "user-123"
    name: "Test User"
`

	if err := os.WriteFile(fixturesPath, []byte(fixturesContent), 0644); err != nil {
		t.Fatalf("Failed to write fixtures file: %v", err)
	}

	// Load fixtures
	if err := LoadFixtures(fixturesPath); err != nil {
		t.Fatalf("LoadFixtures failed: %v", err)
	}

	// Try to resolve unknown fixture
	_, err := ResolveUser("user.unknownFixture")
	if err == nil {
		t.Fatal("Expected error for unknown fixture, got nil")
	}

	if !containsString(err.Error(), "not found") {
		t.Errorf("Expected 'not found' in error message, got: %v", err)
	}
}

func TestLoadFixtures_ComplexExample(t *testing.T) {
	// Test with the actual fixtures.yaml from the example app
	fixturesPath := "../../test/fixtures.yaml"

	// Load fixtures
	if err := LoadFixtures(fixturesPath); err != nil {
		t.Fatalf("LoadFixtures failed: %v", err)
	}

	// Test resolving various fixtures
	testCases := []struct {
		name     string
		ref      string
		verify   func(*testing.T, interface{})
	}{
		{
			name: "validUserA",
			ref:  "user.validUserA",
			verify: func(t *testing.T, v interface{}) {
				user, ok := v.(*entity.User)
				if !ok {
					t.Errorf("Expected *entity.User, got %T", v)
					return
				}
				if user.Name != "Alice" {
					t.Errorf("Expected Name 'Alice', got '%s'", user.Name)
				}
			},
		},
		{
			name: "adminUser",
			ref:  "user.adminUser",
			verify: func(t *testing.T, v interface{}) {
				user, ok := v.(*entity.User)
				if !ok {
					t.Errorf("Expected *entity.User, got %T", v)
					return
				}
				if user.Role != "admin" {
					t.Errorf("Expected Role 'admin', got '%s'", user.Role)
				}
			},
		},
		{
			name: "notFound sentinel",
			ref:  "user.notFound",
			verify: func(t *testing.T, v interface{}) {
				// For nil sentinels, we get a nil typed pointer, which is not equal to nil interface{}
				// We need to check if the concrete value is nil
				if v != nil {
					// Type assert to check the actual value
					if user, ok := v.(*entity.User); ok {
						if user != nil {
							t.Errorf("Expected nil for notFound sentinel, got %v", user)
						}
					} else {
						t.Errorf("Expected *entity.User, got %T", v)
					}
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var value interface{}
			var err error

			// Use type assertion based on the ref
			if containsString(tc.ref, "user.") {
				value, err = ResolveUser(tc.ref)
			} else if containsString(tc.ref, "order.") {
				value, err = ResolveOrder(tc.ref)
			} else {
				t.Fatalf("Unknown ref type: %s", tc.ref)
			}

			if err != nil {
				t.Fatalf("Resolve failed: %v", err)
			}

			tc.verify(t, value)
		})
	}
}

// Helper function to check if string contains substring
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && contains(s, substr))
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr))
}
