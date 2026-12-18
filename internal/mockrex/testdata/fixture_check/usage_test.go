package fixture_check

import (
	"testing"

	"github.com/hmshwt/mockrex/internal/mockrex"
)

// Test fixture usage to simulate missing fixtures
func TestFixtureUsage(t *testing.T) {
	// This simulates using fixtures that may or may not be defined
	mock := mockrex.NewUniversalMocker()
	mock.ApplyFixtures(map[string]interface{}{
		"user.validUser": map[string]interface{}{
			"id":     "user-111",
			"name":   "Test User",
			"email":  "test@example.com",
			"role":   "member",
			"active": true,
		},
		"user.nonExistentUser": map[string]interface{}{
			"id":   "user-999",
			"name": "Ghost User",
		},
	})

	user := mock.GetUser("validUser")
	if user == nil {
		t.Fatal("Failed to get user fixture")
	}

	// This would test that we can get the user
	if user.ID != "user-111" {
		t.Errorf("Expected user ID 'user-111', got '%s'", user.ID)
	}
}
