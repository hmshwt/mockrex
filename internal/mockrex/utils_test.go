package mockrex

import (
	"testing"
)

func TestImportType(t *testing.T) {
	tests := []struct {
		pkgPath  string
		typeName string
		expected string
	}{
		{"mockapp/entity", "User", "entity.User"},
		{"mockapp/ports/typed", "OrderRepo", "typed.OrderRepo"},
		{"mockapp/ports/typed-test", "OrderRepo", "typed.OrderRepo"},
	}

	for _, tt := range tests {
		result := ImportType(tt.pkgPath, tt.typeName)
		if result != tt.expected {
			t.Errorf("ImportType(%q, %q) = %q, want %q", tt.pkgPath, tt.typeName, result, tt.expected)
		}
	}
}
