package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hmshwt/mockrex/internal/mockrex"
	"gopkg.in/yaml.v3"
)

// checkFixtures performs comprehensive fixture drift detection
func checkFixtures(cfg *mockrex.Config) error {
	// Load packages to get struct definitions
	pkgs, err := mockrex.LoadPackages(cfg.Packages)
	if err != nil {
		fmt.Printf("ERROR:Failed to load packages: %v\n", err)
		fmt.Println("1 Error(s)")
		return nil
	}

	// Analyze packages to get struct information
	_, structs, err := mockrex.AnalyzePackages(pkgs)
	if err != nil {
		fmt.Printf("ERROR:Failed to analyze packages: %v\n", err)
		fmt.Println("1 Error(s)")
		return nil
	}

	// Resolve fixtures file path relative to config file directory
	fixturesPath := cfg.FixturesFile
	if cfg.ConfigPath != "" {
		configDir := filepath.Dir(cfg.ConfigPath)
		if !filepath.IsAbs(cfg.FixturesFile) {
			fixturesPath = filepath.Join(configDir, cfg.FixturesFile)
		}
	}

	// Load fixtures from YAML file
	fixtures, err := loadFixturesFromFile(fixturesPath)
	if err != nil {
		fmt.Printf("ERROR:Failed to load fixtures from %s: %v\n", fixturesPath, err)
		fmt.Println("1 Error(s)")
		return nil
	}

	// Find fixture references in code
	referencedFixtures, err := findFixtureReferences(cfg.Packages)
	if err != nil {
		fmt.Printf("ERROR:Failed to find fixture references: %v\n", err)
		fmt.Println("1 Error(s)")
		return nil
	}

	var allErrors []string

	// Check 1: Struct vs YAML field alignment
	structErrors := checkStructFixtureDrift(structs, fixtures)
	allErrors = append(allErrors, structErrors...)

	// Check 2: Missing fixtures (referenced but not defined)
	missingFixtures := findMissingFixtures(fixtures, referencedFixtures)
	for _, ref := range missingFixtures {
		// Format: Missing fixture: 'category.fixturename' [pkg.StructName]
		parts := strings.Split(ref, ".")
		if len(parts) == 2 {
			structName := toStructName(parts[0])
			pkgPath := getPackagePath(structs, parts[0])
			fullStructName := fmt.Sprintf("%s.%s", pkgPath, structName)
			allErrors = append(allErrors, fmt.Sprintf("Missing fixture: '%s' [%s]",
				ref, fullStructName))
		} else {
			allErrors = append(allErrors, fmt.Sprintf("Missing fixture: %s", ref))
		}
	}

	// Check 3: Unused fixtures (defined but not referenced) - only in strict mode
	if cfg.StrictCheck {
		unusedFixtures := findUnusedFixtures(fixtures, referencedFixtures)
		for _, def := range unusedFixtures {
			// Format: Unused fixture: 'category.fixturename' [pkg.StructName]
			parts := strings.Split(def, ".")
			if len(parts) == 2 {
				structName := toStructName(parts[0])
				pkgPath := getPackagePath(structs, parts[0])
				fullStructName := fmt.Sprintf("%s.%s", pkgPath, structName)
				allErrors = append(allErrors, fmt.Sprintf("Unused fixture: '%s' [%s]",
					def, fullStructName))
			} else {
				allErrors = append(allErrors, fmt.Sprintf("Unused fixture: %s", def))
			}
		}
	}

	// Output all errors
	for _, errMsg := range allErrors {
		fmt.Printf("%s\n", errMsg)
	}

	// Final status line
	if len(allErrors) == 0 {
		fmt.Println("OK")
	} else {
		fmt.Printf("%d Error(s)\n", len(allErrors))
	}

	return nil // Never fail - this is report mode only
}

// checkStructFixtureDrift compares struct definitions with YAML fixtures and returns drift issues
func checkStructFixtureDrift(structs []mockrex.StructInfo, fixtures map[string]map[string]Fixture) []string {
	var drift []string

	// Build a map of structs by their YAML name (e.g., "user", "order")
	structMap := make(map[string]mockrex.StructInfo)
	for _, strct := range structs {
		yamlName := toYAMLName(strct.Name)
		structMap[yamlName] = strct
	}

	// Check each fixture category (category name = struct name in lowercase)
	for category, fixtureMap := range fixtures {
		// Find the corresponding struct for this category
		strct, exists := structMap[category]
		if !exists {
			drift = append(drift, fmt.Sprintf("Category '%s' has no matching struct definition", category))
			continue
		}

		// Check a sample fixture from this category to validate schema
		// Get the first non-sentinel fixture
		var firstFixture Fixture
		for fixtureName, fixture := range fixtureMap {
			if fixtureName != "notFound" { // Skip sentinel fixtures
				firstFixture = fixture
				break
			}
		}

		// If all fixtures are sentinel fixtures, skip field validation
		if len(firstFixture.Fields) == 0 {
			continue
		}

		var missingFields []string
		var extraFields []string

		// Check if fixture has all struct fields
		for _, field := range strct.Fields {
			yamlKey := field.YAMLKey
			if _, exists := firstFixture.Fields[yamlKey]; !exists {
				missingFields = append(missingFields, field.Name)
			}
		}

		// Check if fixture has extra fields not in struct
		for yamlKey := range firstFixture.Fields {
			found := false
			for _, field := range strct.Fields {
				if field.YAMLKey == yamlKey {
					found = true
					break
				}
			}
			if !found {
				extraFields = append(extraFields, yamlKey)
			}
		}

		// Report missing fields
		if len(missingFields) > 0 {
			drift = append(drift, fmt.Sprintf("Missing field: '%s' <=> '%s.%s' {%s}",
				category, strct.PackagePath, strct.Name, strings.Join(missingFields, ", ")))
		}

		// Report extra fields
		if len(extraFields) > 0 {
			drift = append(drift, fmt.Sprintf("Extra field: '%s' <=> '%s.%s' {%s}",
				category, strct.PackagePath, strct.Name, strings.Join(extraFields, ", ")))
		}
	}

	return drift
}

// findFixtureReferences scans test files and scenario files for fixture references
func findFixtureReferences(packagePatterns []string) (map[string]string, error) {
	referenced := make(map[string]string)

	// Load packages using the Go packages loader
	pkgs, err := mockrex.LoadPackages(packagePatterns)
	if err != nil {
		return nil, err
	}

	// Collect all package directories to scan
	scannedDirs := make(map[string]bool)
	for _, pkg := range pkgs {
		if pkg.PkgPath == "unsafe" {
			continue
		}
		scannedDirs[pkg.Dir] = true
	}

	// Scan each directory for fixture references
	for dir := range scannedDirs {
		// Find all Go files in the directory (including test files)
		goFiles, err := findGoFilesIncludingTests(dir)
		if err != nil {
			continue // Skip directories we can't read
		}

		for _, goFile := range goFiles {
			// Scan for fixture references
			fileRefs, err := extractFixtureReferences(goFile)
			if err != nil {
				continue // Skip files we can't parse
			}

			for _, ref := range fileRefs {
				referenced[ref] = "test"
			}
		}

		// Also scan scenario files
		scenarioFiles, err := findScenarioFiles(dir)
		if err != nil {
			continue
		}

		for _, scenarioFile := range scenarioFiles {
			fileRefs, err := extractFixtureReferencesFromScenario(scenarioFile)
			if err != nil {
				continue
			}

			for _, ref := range fileRefs {
				referenced[ref] = "scenario"
			}
		}
	}

	return referenced, nil
}

// findMissingFixtures finds fixtures referenced but not defined
func findMissingFixtures(fixtures map[string]map[string]Fixture, referencedFixtures map[string]string) []string {
	var missing []string

	// Build a set of defined fixture names
	defined := make(map[string]bool)
	for category, fixtureMap := range fixtures {
		for fixtureName := range fixtureMap {
			key := fmt.Sprintf("%s.%s", category, fixtureName)
			defined[key] = true
		}
	}

	for ref := range referencedFixtures {
		if !defined[ref] {
			missing = append(missing, ref)
		}
	}

	// Sort for consistent output
	sort.Strings(missing)
	return missing
}

// findUnusedFixtures finds fixtures defined but not referenced
func findUnusedFixtures(fixtures map[string]map[string]Fixture, referencedFixtures map[string]string) []string {
	var unused []string

	// Build a set of referenced fixture names
	referenced := make(map[string]bool)
	for ref := range referencedFixtures {
		referenced[ref] = true
	}

	for category, fixtureMap := range fixtures {
		for fixtureName := range fixtureMap {
			key := fmt.Sprintf("%s.%s", category, fixtureName)
			if !referenced[key] {
				unused = append(unused, key)
			}
		}
	}

	// Sort for consistent output
	sort.Strings(unused)
	return unused
}

// findScenarioFiles finds YAML scenario files in a directory
func findScenarioFiles(dir string) ([]string, error) {
	var scenarioFiles []string

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip files we can't access
		}

		if info.IsDir() {
			return nil
		}

		// Look for scenario YAML files
		if strings.HasSuffix(info.Name(), "_test.yaml") || strings.HasSuffix(info.Name(), "_test.yml") {
			scenarioFiles = append(scenarioFiles, path)
		}

		return nil
	})

	return scenarioFiles, err
}

// findGoFilesIncludingTests finds all Go source files including test files
func findGoFilesIncludingTests(dir string) ([]string, error) {
	var goFiles []string

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		// Skip directories and non-Go files
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		// Only skip generated files (but include test files)
		if strings.HasPrefix(entry.Name(), "gen_") {
			continue
		}

		goFiles = append(goFiles, filepath.Join(dir, entry.Name()))
	}

	return goFiles, nil
}

// extractFixtureReferences extracts fixture references from Go code
func extractFixtureReferences(filePath string) ([]string, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var references []string
	contentStr := string(content)

	// Pattern to match Resolve* function calls
	// Matches: ResolveUser("user.fixtureName"), ResolveOrder("order.fixtureName"), etc.
	pattern := `Resolve([A-Z][a-zA-Z]*)\("([a-z]+)\.([a-zA-Z0-9_]+)"\)`

	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringSubmatch(contentStr, -1)

	for _, match := range matches {
		if len(match) >= 4 {
			// match[2] is the category, match[3] is the fixture name
			ref := fmt.Sprintf("%s.%s", match[2], match[3])
			references = append(references, ref)
		}
	}

	return references, nil
}

// extractFixtureReferencesFromScenario extracts fixture references from scenario YAML files
func extractFixtureReferencesFromScenario(filePath string) ([]string, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var references []string
	contentStr := string(content)

	// Look for patterns like "user.fixtureName" or "order.fixtureName"
	// This matches the fixture reference pattern used in scenarios
	pattern := `([a-z]+)\.([a-zA-Z0-9_]+)`

	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringSubmatch(contentStr, -1)

	// Common fixture categories to filter out false positives
	fixtureCategories := map[string]bool{
		"user":     true,
		"order":    true,
		"product":  true,
		"item":     true,
		"customer": true,
		"account":  true,
		// Add more as needed
	}

	for _, match := range matches {
		if len(match) >= 3 {
			category := match[1]
			fixtureName := match[2]

			// Only include if it's a known fixture category
			if fixtureCategories[category] {
				ref := fmt.Sprintf("%s.%s", category, fixtureName)
				references = append(references, ref)
			}
		}
	}

	return references, nil
}

// toYAMLName converts a struct name to its YAML fixture name
func toYAMLName(structName string) string {
	// Convert "UserName" -> "user_name"
	var result []rune
	for i, r := range structName {
		if i > 0 && r >= 'A' && r <= 'Z' {
			result = append(result, '_')
		}
		if r >= 'A' && r <= 'Z' {
			result = append(result, r+32)
		} else {
			result = append(result, r)
		}
	}
	return string(result)
}

// toStructName converts a YAML category name to struct name
func toStructName(category string) string {
	// Convert "user" -> "User", "order" -> "Order"
	if len(category) == 0 {
		return category
	}
	// Capitalize first letter
	result := []rune{rune(category[0]) - 32}
	if len(category) > 1 {
		result = append(result, []rune(category[1:])...)
	}
	return string(result)
}

// getPackagePath finds the package path for a given struct category
func getPackagePath(structs []mockrex.StructInfo, category string) string {
	// Convert category to struct name and find matching struct
	structName := toStructName(category)
	for _, strct := range structs {
		if strct.Name == structName {
			return strct.PackagePath
		}
	}
	return "unknown"
}

// Fixture represents a parsed YAML fixture
type Fixture struct {
	Fields map[string]interface{}
}

// loadFixturesFromFile parses fixtures.yaml and returns structured fixture data
func loadFixturesFromFile(fixturesPath string) (map[string]map[string]Fixture, error) {
	fixtures := make(map[string]map[string]Fixture)

	// Read fixtures file
	content, err := os.ReadFile(fixturesPath)
	if err != nil {
		return nil, err
	}

	// Parse YAML
	var yamlFixtures map[string]map[string]interface{}
	if err := yaml.Unmarshal(content, &yamlFixtures); err != nil {
		return nil, fmt.Errorf("invalid YAML in fixtures file: %w", err)
	}

	// Convert to Fixture struct
	for category, fixtureMap := range yamlFixtures {
		fixtures[category] = make(map[string]Fixture)
		for fixtureName, fixtureData := range fixtureMap {
			fixture := Fixture{Fields: make(map[string]interface{})}

			// Handle both simple maps and nested structures
			if data, ok := fixtureData.(map[string]interface{}); ok {
				for k, v := range data {
					fixture.Fields[k] = v
				}
			}

			fixtures[category][fixtureName] = fixture
		}
	}

	return fixtures, nil
}
