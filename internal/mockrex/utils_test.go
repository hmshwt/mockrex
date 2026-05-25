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
		{"github.com/hmshwt/mockrex/examples/mockapp/entity", "User", "entity.User"},
		{"github.com/hmshwt/mockrex/examples/mockapp/ports/typed", "OrderRepo", "typed.OrderRepo"},
		{"github.com/hmshwt/mockrex/examples/mockapp/ports/typed-test", "OrderRepo", "typed.OrderRepo"},
	}

	for _, tt := range tests {
		result := ImportType(tt.pkgPath, tt.typeName)
		if result != tt.expected {
			t.Errorf("ImportType(%q, %q) = %q, want %q", tt.pkgPath, tt.typeName, result, tt.expected)
		}
	}
}
