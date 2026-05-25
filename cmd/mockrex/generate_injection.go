package main

import (
	"fmt"

	"github.com/hmshwt/mockrex/internal/mockrex"
)

// insertGoGenerate inserts //go:generate comments into source files
func insertGoGenerate(interfaces []mockrex.InterfaceInfo, cfg *mockrex.Config) error {
	fmt.Println("Inserting go:generate comments...")

	// Group interfaces by package directory
	pkgInterfaces := make(map[string][]mockrex.InterfaceInfo)
	for _, iface := range interfaces {
		pkgInterfaces[iface.PackageDir] = append(pkgInterfaces[iface.PackageDir], iface)
	}

	totalInserted := 0
	for pkgDir, ifaces := range pkgInterfaces {
		inserted, err := insertGoGenerateInPackage(pkgDir, ifaces, cfg)
		if err != nil {
			return fmt.Errorf("failed to insert go:generate in package %s: %w", pkgDir, err)
		}
		totalInserted += inserted
	}

	if totalInserted > 0 {
		fmt.Printf("✅ Inserted %d go:generate comment(s)\n", totalInserted)
	} else {
		fmt.Println("ℹ️  No new go:generate comments needed (already present)")
	}

	return nil
}

// insertGoGenerateInPackage inserts go:generate comments into a package's source files
func insertGoGenerateInPackage(pkgDir string, interfaces []mockrex.InterfaceInfo, cfg *mockrex.Config) (int, error) {
	// Find Go files in the package directory
	goFiles, err := findGoFiles(pkgDir)
	if err != nil {
		return 0, fmt.Errorf("failed to find Go files: %w", err)
	}

	if len(goFiles) == 0 {
		return 0, fmt.Errorf("no Go files found in %s", pkgDir)
	}

	inserted := 0
	generateComment := "//go:generate mockrex"

	// For each interface, find its definition file and insert the comment
	for _, iface := range interfaces {
		for _, goFile := range goFiles {
			// Check if this file contains the interface definition
			contains, err := fileContainsInterface(goFile, iface.Name)
			if err != nil {
				return 0, fmt.Errorf("failed to check file %s: %w", goFile, err)
			}

			if contains {
				// Check if go:generate comment already exists
				hasGenerate, err := fileHasGenerateComment(goFile, generateComment)
				if err != nil {
					return 0, fmt.Errorf("failed to check generate comment in %s: %w", goFile, err)
				}

				if !hasGenerate {
					// Insert the comment after the package declaration
					if err := insertGenerateComment(goFile, generateComment); err != nil {
						return 0, fmt.Errorf("failed to insert generate comment in %s: %w", goFile, err)
					}
					fmt.Printf("  Inserted go:generate in %s for interface %s\n", goFile, iface.Name)
					inserted++
				}
				break // Found the file for this interface, move to next interface
			}
		}
	}

	return inserted, nil
}
