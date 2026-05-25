package mockrex

import (
	"strings"
)

// GroupInterfacesByDir groups interfaces by their package directory.
// This eliminates duplicate interface grouping logic that was previously in writer.go.
func GroupInterfacesByDir(interfaces []InterfaceInfo) map[string][]InterfaceInfo {
	result := make(map[string][]InterfaceInfo)
	for _, iface := range interfaces {
		result[iface.PackageDir] = append(result[iface.PackageDir], iface)
	}
	return result
}

// FilterExportedStructs removes unexported structs from the list.
// This eliminates duplicate filtering logic that was previously in writer.go.
func FilterExportedStructs(structs []StructInfo) []StructInfo {
	var exported []StructInfo
	for _, s := range structs {
		if len(s.Name) > 0 && s.Name[0] >= 'a' && s.Name[0] <= 'z' {
			continue // Skip unexported structs
		}
		exported = append(exported, s)
	}
	return exported
}

// GetUniquePackagePaths extracts unique package paths from structs.
// This utility was previously getUniquePackagePaths in writer.go.
func GetUniquePackagePaths(structs []StructInfo) map[string]string {
	uniquePaths := make(map[string]string)
	for _, s := range structs {
		if s.PackagePath != "" {
			uniquePaths[s.PackagePath] = s.PackageName
		}
	}
	return uniquePaths
}

// ImportType generates the proper import path for a type.
// For example, "github.com/.../entity.User" becomes "entity.User".
// This utility was previously importType in writer.go.
func ImportType(pkgPath, typeName string) string {
	// Extract the package name from the path
	parts := strings.Split(pkgPath, "/")
	if len(parts) == 0 {
		return typeName
	}

	// Get the last component as the package name
	pkgName := parts[len(parts)-1]

	// Handle special cases where the package name might be different
	if strings.HasSuffix(pkgName, "-test") {
		pkgName = strings.TrimSuffix(pkgName, "-test")
	}

	return pkgName + "." + typeName
}
