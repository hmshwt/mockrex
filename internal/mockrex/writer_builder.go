package mockrex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"golang.org/x/tools/go/packages"

	mt "github.com/hmshwt/mockrex/internal/mockrex/template"
)

// WriteBuilders generates the test/builders/gen_builders.go file.
// If outputPath is provided, builders are written to disk. Otherwise, the content is returned.
func WriteBuilders(outputPath string, structs []StructInfo, allPkgs []*packages.Package) ([]byte, error) {
	// Filter out unexported structs using utility function
	exportedStructs := FilterExportedStructs(structs)

	// Prepare template data
	data := struct {
		Structs            []StructInfo
		UniquePackagePaths map[string]string
	}{
		Structs:            exportedStructs,
		UniquePackagePaths: GetUniquePackagePaths(exportedStructs),
	}

	// Render the template using common renderer
	formatted, err := mt.RenderTemplate("builders", buildersTemplate, data, template.FuncMap{
		"toLower":    strings.ToLower,
		"importType": ImportType,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to render template: %w", err)
	}

	if outputPath != "" {
		// Create the output directory if it doesn't exist
		if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create output directory: %w", err)
		}
		// Write to file
		if err := os.WriteFile(outputPath, formatted, 0644); err != nil {
			return nil, fmt.Errorf("failed to write output file: %w", err)
		}
	}

	return formatted, nil
}
