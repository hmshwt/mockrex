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

// checkFixtures performs fixture drift detection
func checkFixtures(cfg *mockrex.Config) error {
	fmt.Println("Checking for fixture drift...")

	// Load defined fixtures from fixtures.yaml
	definedFixtures, err := loadDefinedFixtures(cfg.FixturesFile)
	if err != nil {
		return fmt.Errorf("failed to load fixtures from %s: %w", cfg.FixturesFile, err)
	}

	// Find fixture references in test files and scenario files
	referencedFixtures, err := findFixtureReferences(cfg.Packages)
	if err != nil {
		return fmt.Errorf("failed to find fixture references: %w", err)
	}

	// Compare to find MISSING and UNUSED fixtures
	missing := findMissingFixtures(definedFixtures, referencedFixtures)
	unused := findUnusedFixtures(definedFixtures, referencedFixtures)

	// Report results
	hasIssues := false

	if len(missing) > 0 {
		hasIssues = true
		fmt.Println("❌ MISSING fixtures (referenced but not defined):")
		for _, ref := range missing {
			fmt.Printf("   - %s\n", ref)
		}
		fmt.Println()
	}

	if len(unused) > 0 {
		hasIssues = true
		fmt.Println("⚠️  UNUSED fixtures (defined but never referenced):")
		for _, def := range unused {
			fmt.Printf("   - %s\n", def)
		}
		fmt.Println()
	}

	if !hasIssues {
		fmt.Println("✅ No fixture drift detected - all fixtures are properly defined and used")
		return nil
	}

	// In strict mode, fail on unused fixtures
	if cfg.CheckFixturesStrict && len(unused) > 0 {
		return fmt.Errorf("fixture drift detected: %d unused fixture(s) in strict mode", len(unused))
	}

	// In non-strict mode, fail only on missing fixtures
	if len(missing) > 0 {
		return fmt.Errorf("fixture drift detected: %d missing fixture(s)", len(missing))
	}

	return nil
}

// loadDefinedFixtures parses fixtures.yaml and returns a map of defined fixtures
func loadDefinedFixtures(fixturesPath string) (map[string]string, error) {
	defined := make(map[string]string)

	// Read fixtures file
	content, err := os.ReadFile(fixturesPath)
	if err != nil {
		return nil, err
	}

	// Parse YAML
	var fixtures map[string]map[string]interface{}
	if err := yaml.Unmarshal(content, &fixtures); err != nil {
		return nil, fmt.Errorf("invalid YAML in fixtures file: %w", err)
	}

	// Extract all defined fixtures in format "category.fixtureName"
	for category, fixtures := range fixtures {
		for fixtureName := range fixtures {
			key := fmt.Sprintf("%s.%s", category, fixtureName)
			defined[key] = category
		}
	}

	return defined, nil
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

// findMissingFixtures finds fixtures referenced but not defined
func findMissingFixtures(definedFixtures, referencedFixtures map[string]string) []string {
	var missing []string

	for ref := range referencedFixtures {
		if _, defined := definedFixtures[ref]; !defined {
			missing = append(missing, ref)
		}
	}

	// Sort for consistent output
	sort.Strings(missing)
	return missing
}

// findUnusedFixtures finds fixtures defined but not referenced
func findUnusedFixtures(definedFixtures, referencedFixtures map[string]string) []string {
	var unused []string

	for def := range definedFixtures {
		if _, referenced := referencedFixtures[def]; !referenced {
			unused = append(unused, def)
		}
	}

	// Sort for consistent output
	sort.Strings(unused)
	return unused
}
