package utils

import (
	"testing"
)

func TestToSnakeCase(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ID", "id"},
		{"CamelCase", "camel_case"},
		{"orderID", "order_id"},
		{"UserID", "user_id"},
		{"MyStruct", "my_struct"},
		{"simple", "simple"},
	}

	for _, tt := range tests {
		result := ToSnakeCase(tt.input)
		if result != tt.expected {
			t.Errorf("ToSnakeCase(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}
