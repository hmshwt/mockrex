package utils

import (
	"strings"
)

// ToSnakeCase converts a CamelCase string to snake_case.
func ToSnakeCase(s string) string {
	var result []rune
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			// Add underscore before uppercase if it's not the first letter
			// and either the previous or next character is lowercase.
			// This handles acronyms like ID -> id.
			prevLower := (i > 0 && s[i-1] >= 'a' && s[i-1] <= 'z')
			nextLower := (i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z')

			if prevLower || nextLower {
				result = append(result, '_')
			}
		}
		result = append(result, rune(strings.ToLower(string(r))[0]))
	}
	return string(result)
}
