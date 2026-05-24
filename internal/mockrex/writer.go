package mockrex

import (
	_ "embed"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"golang.org/x/tools/go/packages"
	goimports "golang.org/x/tools/imports"
)

//go:embed templates/builders.tmpl
var buildersTemplate string

//go:embed templates/mock.tmpl
var mockTemplate string

//go:embed templates/universal_mock.tmpl
var universalMockTemplate string

//go:embed templates/apply_fixtures.tmpl
var applyFixturesTemplate string

// WriteBuilders generates the test/builders/gen_builders.go file.
// If outputPath is provided, builders are written to disk. Otherwise, the content is returned.
func WriteBuilders(outputPath string, structs []StructInfo, allPkgs []*packages.Package) ([]byte, error) {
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
		Structs            []StructInfo
		UniquePackagePaths map[string]string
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
		return nil, fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("failed to execute template: %w", err)
	}

	// Format the generated Go code with goimports
	formatted, err := goimports.Process("gen_builders.go", buf.Bytes(), &goimports.Options{
		TabWidth:  8,
		TabIndent: true,
		Comments:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to format generated code: %w", err)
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

// MockTemplateData contains data for generating mock templates.
type MockTemplateData struct {
	PackageName string
	Interfaces  []InterfaceTemplateData
	Imports     []string
}

// InterfaceTemplateData contains information about a single interface for templates.
type InterfaceTemplateData struct {
	Name          string
	Methods       []TemplateMethodInfo
	HasUnexported bool
}

// TemplateMethodInfo contains method information for templates.
type TemplateMethodInfo struct {
	Name            string
	Params          []TemplateParamInfo
	Results         []TemplateParamInfo
	IsVariadic      bool
	BuilderCategory string // populated if first return is a known fixture type
	HasErrorReturn  bool
	HasUnexported   bool // true if parent interface has unexported types
}

// TemplateParamInfo contains parameter information for templates.
type TemplateParamInfo struct {
	Name       string
	TypeExpr   string
	IsVariadic bool
}

// WriteMocks generates mock files for each interface package.
// If outputPath is provided, mocks are written to disk. Otherwise, the content is returned in a map (packageDir -> content).
func WriteMocks(interfaces []InterfaceInfo, allPkgs []*packages.Package, forceTyped bool, outputPath string) (map[string][]byte, error) {
	// Group interfaces by package directory
	pkgInterfaces := make(map[string][]InterfaceInfo)
	for _, iface := range interfaces {
		pkgInterfaces[iface.PackageDir] = append(pkgInterfaces[iface.PackageDir], iface)
	}

	results := make(map[string][]byte)

	// Generate mocks for each package
	for pkgDir, interfaces := range pkgInterfaces {
		content, err := generateMockContent(interfaces, allPkgs, forceTyped)
		if err != nil {
			return nil, fmt.Errorf("failed to generate mocks for package %s: %w", pkgDir, err)
		}

		if outputPath != "" {
			// Write to file if path is specified
			outputFilePath := filepath.Join(pkgDir, "gen_mocks.go")
			if err := os.WriteFile(outputFilePath, content, 0644); err != nil {
				return nil, fmt.Errorf("failed to write output file: %w", err)
			}
		}
		results[pkgDir] = content
	}

	return results, nil
}

// generateMockContent generates the content for mock files as a byte slice.
func generateMockContent(interfaces []InterfaceInfo, allPkgs []*packages.Package, forceTyped bool) ([]byte, error) {
	// Group interfaces by mode (typed vs universal)
	var typedInterfaces []InterfaceTemplateData
	var universalInterfaces []InterfaceTemplateData

	// Collect unique imports across all interfaces
	importsSet := make(map[string]bool)

	for _, iface := range interfaces {
		itd := InterfaceTemplateData{
			Name:          iface.Name,
			HasUnexported: iface.HasUnexported,
		}

		for _, imp := range iface.Imports {
			importsSet[imp] = true
		}

		for _, method := range iface.Methods {
			templateMethod := TemplateMethodInfo{
				Name:       method.Name,
					BuilderCategory: method.BuilderCategory,
					HasErrorReturn:  method.HasErrorReturn,
					HasUnexported:   iface.HasUnexported,
				IsVariadic: method.IsVariadic,
			}

			// Process params
			for _, param := range method.Params {
				templateMethod.Params = append(templateMethod.Params, TemplateParamInfo{
					Name:       param.Name,
					TypeExpr:   param.TypeExpr,
					IsVariadic: param.IsVariadic,
				})
			}

			// Process results
			for _, result := range method.Results {
				templateMethod.Results = append(templateMethod.Results, TemplateParamInfo{
					Name:       result.Name,
					TypeExpr:   result.TypeExpr,
					IsVariadic: result.IsVariadic,
				})
			}

			itd.Methods = append(itd.Methods, templateMethod)
		}

		if iface.HasUnexported || forceTyped {
			typedInterfaces = append(typedInterfaces, itd)
		} else {
			universalInterfaces = append(universalInterfaces, itd)
		}
	}

	var importPaths []string
	for imp := range importsSet {
		importPaths = append(importPaths, imp)
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated by mockrex — DO NOT EDIT.\n")
	buf.WriteString(fmt.Sprintf("package %s\n\n", interfaces[0].PackageName))

	// Write imports
	buf.WriteString("import (\n")
	buf.WriteString("\t\"sync\"\n")
	buf.WriteString("\t\"testing\"\n")
	buf.WriteString("\t\"reflect\"\n") // Universal mock needs this
	for _, imp := range importPaths {
		buf.WriteString(fmt.Sprintf("\t\"%s\"\n", imp))
	}
	buf.WriteString(")\n\n")

	// Helper to render templates
	render := func(tmplStr string, data interface{}) error {
		tmpl, err := template.New("mock").Funcs(template.FuncMap{
			"sub": func(a, b int) int { return a - b },
		}).Parse(tmplStr)
		if err != nil {
			return err
		}
		return tmpl.Execute(&buf, data)
	}

	// Generate Typed Mocks
	if len(typedInterfaces) > 0 {
		data := MockTemplateData{
			PackageName: interfaces[0].PackageName,
			Interfaces:  typedInterfaces,
		}
		if err := render(mockTemplate, data); err != nil {
			return nil, err
		}
	}

	// Generate Universal Mock
	if len(universalInterfaces) > 0 {
		data := MockTemplateData{
			PackageName: interfaces[0].PackageName,
			Interfaces:  universalInterfaces,
		}
		if err := render(universalMockTemplate, data); err != nil {
			return nil, err
		}
	}

	// Format the generated Go code with goimports
	formatted, err := goimports.Process("gen_mocks.go", buf.Bytes(), &goimports.Options{
		TabWidth:  8,
		TabIndent: true,
		Comments:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to format generated code: %w", err)
	}

	return formatted, nil
}

// WriteApplyFixtures generates apply_fixtures.go files for each interface package.
// If outputPath is provided, files are written to disk. Otherwise, content is returned in a map.
func WriteApplyFixtures(interfaces []InterfaceInfo, allPkgs []*packages.Package, outputPath string) (map[string][]byte, error) {
	// Group interfaces by package directory
	pkgInterfaces := make(map[string][]InterfaceInfo)
	for _, iface := range interfaces {
		pkgInterfaces[iface.PackageDir] = append(pkgInterfaces[iface.PackageDir], iface)
	}

	results := make(map[string][]byte)

	// Generate apply_fixtures.go for each package
	for pkgDir, ifaces := range pkgInterfaces {
		content, err := generateApplyFixturesContent(ifaces, allPkgs)
		if err != nil {
			return nil, fmt.Errorf("failed to generate apply_fixtures for package %s: %w", pkgDir, err)
		}

		if outputPath != "" {
			// Write to file if path is specified
			outputFilePath := filepath.Join(pkgDir, "apply_fixtures.go")
			if err := os.WriteFile(outputFilePath, content, 0644); err != nil {
				return nil, fmt.Errorf("failed to write output file: %w", err)
			}
		}
		results[pkgDir] = content
	}

	return results, nil
}

// generateApplyFixturesContent generates the content for apply_fixtures.go files.
func generateApplyFixturesContent(interfaces []InterfaceInfo, allPkgs []*packages.Package) ([]byte, error) {
	// Collect unique imports
	importsSet := make(map[string]bool)
	importsSet["testing"] = true
	importsSet["fmt"] = true
	importsSet["strings"] = true

	// Check if any interface has methods with BuilderCategory
	needsBuildersImport := false
	for _, iface := range interfaces {
		for _, method := range iface.Methods {
			if method.BuilderCategory != "" {
				needsBuildersImport = true
				break
			}
		}
		if needsBuildersImport {
			break
		}
	}

	// Prepare template data
	data := struct {
		PackageName         string
		Interfaces          []InterfaceTemplateData
		NeedsBuildersImport bool
	}{
		PackageName:         interfaces[0].PackageName,
		NeedsBuildersImport: needsBuildersImport,
	}

	// Convert interfaces to template format
	for _, iface := range interfaces {
		itd := InterfaceTemplateData{
			Name: iface.Name,
		HasUnexported: iface.HasUnexported,
		}

		for _, method := range iface.Methods {
			templateMethod := TemplateMethodInfo{
				Name:            method.Name,
				BuilderCategory: method.BuilderCategory,
				HasErrorReturn:  method.HasErrorReturn,
				HasUnexported:   iface.HasUnexported,
			}
			itd.Methods = append(itd.Methods, templateMethod)
		}

		data.Interfaces = append(data.Interfaces, itd)
	}

	// Parse and execute template
	tmpl, err := template.New("apply_fixtures.tmpl").Funcs(template.FuncMap{
		"title": strings.Title,
	}).Parse(applyFixturesTemplate)
	if err != nil {
		return nil, fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated by mockrex — DO NOT EDIT.\n")
	buf.WriteString(fmt.Sprintf("package %s\n\n", data.PackageName))

	// Write imports
	buf.WriteString("import (\n")
	for imp := range importsSet {
		buf.WriteString(fmt.Sprintf("\t\"%s\"\n", imp))
	}
	if needsBuildersImport {
		// Find the builders import path
		for _, pkg := range allPkgs {
			if strings.HasSuffix(pkg.PkgPath, "/test/builders") {
				buf.WriteString(fmt.Sprintf("\t\"%s\"\n", pkg.PkgPath))
				break
			}
		}
	}
	buf.WriteString(")\n\n")

	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("failed to execute template: %w", err)
	}

	// Format with goimports
	formatted, err := goimports.Process("apply_fixtures.go", buf.Bytes(), &goimports.Options{
		TabWidth:  8,
		TabIndent: true,
		Comments:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to format generated code: %w", err)
	}

	return formatted, nil
}
