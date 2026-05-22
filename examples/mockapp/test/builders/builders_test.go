package builders

import (
	"testing"
)

func TestUserBuilder_WithMethods_SetFields(t *testing.T) {
	user := NewUserBuilder().
		WithID("user-123").
		WithName("Alice").
		WithRole("member").
		WithActive(true).
		Build()

	if user.ID != "user-123" {
		t.Errorf("Expected ID to be 'user-123', got '%s'", user.ID)
	}
	if user.Name != "Alice" {
		t.Errorf("Expected Name to be 'Alice', got '%s'", user.Name)
	}
	if user.Role != "member" {
		t.Errorf("Expected Role to be 'member', got '%s'", user.Role)
	}
	if user.Active != true {
		t.Errorf("Expected Active to be true, got %v", user.Active)
	}
}

func TestUserBuilder_Build_ReturnsFreshPointer(t *testing.T) {
	builder := NewUserBuilder().
		WithID("user-123").
		WithName("Alice")

	user1 := builder.Build()
	user2 := builder.Build()

	if user1 == user2 {
		t.Error("Expected different pointers from Build() calls")
	}

	// Modifying one should not affect the other
	user1.Name = "Bob"
	if user2.Name == "Bob" {
		t.Error("Modifying one built value should not affect another")
	}
}

func TestUserBuilder_Build_DoesNotShareState(t *testing.T) {
	builder := NewUserBuilder()

	user1 := builder.WithID("user-1").WithName("Alice").Build()
	user2 := builder.WithID("user-2").WithName("Bob").Build()

	if user1.ID == user2.ID {
		t.Error("Expected different IDs")
	}
	if user1.Name == user2.Name {
		t.Error("Expected different Names")
	}
}

func TestUserBuilder_FromMap_AllSupportedTypes(t *testing.T) {
	testCases := []struct {
		name   string
		input  map[string]interface{}
		verify func(*testing.T, *UserBuilder)
	}{
		{
			name: "string fields",
			input: map[string]interface{}{
				"id":   "user-123",
				"name": "Alice",
				"role": "member",
			},
			verify: func(t *testing.T, b *UserBuilder) {
				user := b.Build()
				if user.ID != "user-123" {
					t.Errorf("Expected ID 'user-123', got '%s'", user.ID)
				}
				if user.Name != "Alice" {
					t.Errorf("Expected Name 'Alice', got '%s'", user.Name)
				}
				if user.Role != "member" {
					t.Errorf("Expected Role 'member', got '%s'", user.Role)
				}
			},
		},
		{
			name: "bool field",
			input: map[string]interface{}{
				"active": true,
			},
			verify: func(t *testing.T, b *UserBuilder) {
				user := b.Build()
				if user.Active != true {
					t.Errorf("Expected Active true, got %v", user.Active)
				}
			},
		},
		{
			name: "mixed types",
			input: map[string]interface{}{
				"id":     "user-123",
				"name":   "Alice",
				"active": false,
			},
			verify: func(t *testing.T, b *UserBuilder) {
				user := b.Build()
				if user.ID != "user-123" {
					t.Errorf("Expected ID 'user-123', got '%s'", user.ID)
				}
				if user.Active != false {
					t.Errorf("Expected Active false, got %v", user.Active)
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			builder := NewUserBuilder()
			_, err := builder.FromMap(tc.input)
			if err != nil {
				t.Fatalf("FromMap failed: %v", err)
			}
			tc.verify(t, builder)
		})
	}
}

func TestUserBuilder_FromMap_IgnoresUnknownKeys(t *testing.T) {
	builder := NewUserBuilder()
	input := map[string]interface{}{
		"id":          "user-123",
		"unknown_key": "should_not_cause_error",
	}

	_, err := builder.FromMap(input)
	if err != nil {
		t.Fatalf("FromMap should not error on unknown keys: %v", err)
	}

	user := builder.Build()
	if user.ID != "user-123" {
		t.Errorf("Expected ID 'user-123', got '%s'", user.ID)
	}
}

func TestOrderBuilder_WithMethods_SetFields(t *testing.T) {
	order := NewOrderBuilder().
		WithID("order-123").
		WithUserID("user-456").
		WithAmount(int64(100)).
		WithStatus("pending").
		WithCompleted(false).
		Build()

	if order.ID != "order-123" {
		t.Errorf("Expected ID to be 'order-123', got '%s'", order.ID)
	}
	if order.UserID != "user-456" {
		t.Errorf("Expected UserID to be 'user-456', got '%s'", order.UserID)
	}
	if order.Amount != int64(100) {
		t.Errorf("Expected Amount to be 100, got %d", order.Amount)
	}
	if order.Status != "pending" {
		t.Errorf("Expected Status to be 'pending', got '%s'", order.Status)
	}
	if order.Completed != false {
		t.Errorf("Expected Completed to be false, got %v", order.Completed)
	}
}
