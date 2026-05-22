package mockrex

import (
	_ "embed"
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"golang.org/x/tools/go/packages"
)

//go:embed templates/builders.tmpl
var buildersTemplate string

// WriteBuilders generates the test/builders/gen_builders.go file.
func WriteBuilders(outputPath string, structs []StructInfo, allPkgs []*packages.Package) error {
	// Create the output directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Filter out unexported structs
	var exportedStructs []StructInfo
	for _, s := range structs {
		if len(s.Name) > 0 && s.Name[0] >= 'a' && s.Name[0] <= 'z' {
			continue // Skip unexported structs
		}
		exportedStructs = append(exportedStructs, s)
	}

	// Prepare template data
	data := struct {
		Structs             []StructInfo
		UniquePackagePaths  map[string]string
	}{
		Structs:            exportedStructs,
		UniquePackagePaths: getUniquePackagePaths(exportedStructs),
	}

	// Parse and execute the template
	tmpl, err := template.New("builders.tmpl").Funcs(template.FuncMap{
		"toLower":    strings.ToLower,
		"importType": importType,
	}).Parse(buildersTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	// Format the generated Go code
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("failed to format generated code: %w", err)
	}

	// Write to file
	if err := os.WriteFile(outputPath, formatted, 0644); err != nil {
		return fmt.Errorf("failed to write output file: %w", err)
	}

	return nil
}

// importType generates the proper import path for a type.
// For example, "github.com/.../entity.User" becomes "entity.User".
func importType(pkgPath, typeName string) string {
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

// getUniquePackagePaths extracts unique package paths from structs.
func getUniquePackagePaths(structs []StructInfo) map[string]string {
	uniquePaths := make(map[string]string)
	for _, s := range structs {
		if s.PackagePath != "" {
			uniquePaths[s.PackagePath] = s.PackageName
		}
	}
	return uniquePaths
}
