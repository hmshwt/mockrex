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
		fmt.Println("Code generation not yet implemented in Phase 1")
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
		fmt.Print("  Fields:")
		if len(strct.Fields) == 0 {
			fmt.Print(" (not yet extracted - Phase 2)")
		} else {
			for _, field := range strct.Fields {
				fmt.Printf("\n    %s %s", field.Name, field.TypeExpr)
			}
		}
		fmt.Println()
		fmt.Println()
	}
}
