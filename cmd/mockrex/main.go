package main

import (
	"fmt"
	"log"
	"os"

	"github.com/hmshwt/mockrex/internal/mockrex"
)

func main() {
	// Parse flags
	cfg, err := mockrex.ParseFlags(os.Args[1:])
	if err != nil {
		log.Fatalf("Failed to parse flags: %v", err)
	}

	if len(cfg.Packages) == 0 {
		fmt.Println("Usage: mockrex -packages <pattern> [-dry-run]")
		fmt.Println("Example: mockrex -packages ./internal/... -dry-run")
		os.Exit(1)
	}

	// Load packages
	pkgs, err := mockrex.LoadPackages(cfg.Packages)
	if err != nil {
		log.Fatalf("Failed to load packages: %v", err)
	}

	// Analyze packages
	interfaces, structs, err := mockrex.AnalyzePackages(pkgs)
	if err != nil {
		log.Fatalf("Failed to analyze packages: %v", err)
	}

	// Print results if dry-run
	if cfg.DryRun {
		printDryRunResults(interfaces, structs)
	} else {
		fmt.Printf("Found %d interfaces and %d structs\n", len(interfaces), len(structs))

		// Generate builders
		outputPath := cfg.BuildersOut
		if len(structs) > 0 {
			fmt.Printf("Generating %s...\n", outputPath)
			if _, err := mockrex.WriteBuilders(outputPath, structs, pkgs); err != nil {
				log.Fatalf("Failed to generate builders: %v", err)
			}
			fmt.Printf("✅ Generated %s\n", outputPath)
		} else {
			fmt.Println("No structs found to generate builders for")
		}

		// Generate mocks
		if len(interfaces) > 0 {
			fmt.Printf("Generating mocks for %d interfaces...\n", len(interfaces))
			if _, err := mockrex.WriteMocks(interfaces, pkgs, cfg.ForceTyped, "gen_mocks.go"); err != nil {
				log.Fatalf("Failed to generate mocks: %v", err)
			}
			fmt.Printf("✅ Generated mocks\n")

			// Generate apply_fixtures.go
			fmt.Printf("Generating apply_fixtures.go...\n")
			if _, err := mockrex.WriteApplyFixtures(interfaces, pkgs, "apply_fixtures.go"); err != nil {
				log.Fatalf("Failed to generate apply_fixtures: %v", err)
			}
			fmt.Printf("✅ Generated apply_fixtures.go\n")
		} else {
			fmt.Println("No interfaces found to generate mocks for")
		}
	}
}

func printDryRunResults(interfaces []mockrex.InterfaceInfo, structs []mockrex.StructInfo) {
	fmt.Println("=== DRY RUN RESULTS ===")
	fmt.Println()

	for _, iface := range interfaces {
		fmt.Printf("Found interface: %s.%s\n", iface.PackageName, iface.Name)
		fmt.Printf("  Package: %s\n", iface.PackagePath)
		if iface.HasUnexported {
			fmt.Printf("  Mode: TYPED (has unexported types)\n")
		} else {
			fmt.Printf("  Mode: UNIVERSAL (all exported types)\n")
		}
		fmt.Println("  Methods:")
		for _, method := range iface.Methods {
			fmt.Printf("    %s%s\n", method.Name, method.Signature)
		}
		fmt.Println()
	}

	for _, strct := range structs {
		fmt.Printf("Found struct (via port method): %s.%s\n", strct.PackageName, strct.Name)
		fmt.Printf("  Package: %s\n", strct.PackagePath)
		fmt.Printf("  Fields:")
		if len(strct.Fields) == 0 {
			fmt.Print(" (none found - unexported or empty struct)")
		}
		fmt.Println()
		for _, field := range strct.Fields {
			fmt.Printf("    %s %s (yaml: %s)\n", field.Name, field.TypeExpr, field.YAMLKey)
		}
		fmt.Println()
	}
}
