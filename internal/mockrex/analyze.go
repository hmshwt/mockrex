package mockrex

import (
	"go/types"
	"os"
	"path/filepath"

	"golang.org/x/tools/go/packages"

	"github.com/hmshwt/mockrex/internal/mockrex/utils"
)

// ResolveFixtureCategory maps return types to fixture categories using the config map.
func (a *Analyzer) ResolveFixtureCategory(returnType string) (string, bool) {
	for category, typeExpr := range a.Config.FixtureBuilderMap {
		if typeExpr == returnType {
			return category, true
		}
	}
	return "", false
}

// AnalyzePackages analyzes loaded packages and extracts interface and struct information.
func AnalyzePackages(pkgs []*packages.Package) ([]InterfaceInfo, []StructInfo, error) {
	// Try to load config from a common parent directory
	var cfg *Config

	// Find a common parent directory for all packages
	if len(pkgs) > 0 {
		// Start with the first package's directory and go up to find mockrex.yaml
		configDir := pkgs[0].Dir
		for configDir != "/" && configDir != "." {
			configPath := configDir + "/mockrex.yaml"
			// Check if file exists first
			if _, err := os.Stat(configPath); err == nil {
				cfg, _ = LoadConfig(configPath)
				if cfg != nil && len(cfg.FixtureBuilderMap) > 0 {
					break
				}
			}
			// Go up one directory
			configDir = filepath.Dir(configDir)
		}
	}

	// If no config found, try current directory
	if cfg == nil || len(cfg.FixtureBuilderMap) == 0 {
		cfg, _ = LoadConfig("mockrex.yaml")
		if cfg == nil {
			cfg = &Config{FixtureBuilderMap: make(map[string]string)}
		}
	}

	a := &Analyzer{Config: cfg}
	return a.Analyze(pkgs)
}

// Analyze analyzes loaded packages and extracts interface and struct information.
func (a *Analyzer) Analyze(pkgs []*packages.Package) ([]InterfaceInfo, []StructInfo, error) {
	var interfaces []InterfaceInfo
	var structs []StructInfo

	// Pass 1: Find all interfaces and collect structs used in methods
	structTypes := make(map[string]*types.Named)
	for _, pkg := range pkgs {
		if pkg.Name == "" {
			continue // Skip invalid packages
		}

		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			if !obj.Exported() {
				continue
			}

			// Check if this is an interface type
			iface, isIface := obj.Type().Underlying().(*types.Interface)
			if isIface {
				ifaceInfo := InterfaceInfo{
					PackagePath: pkg.PkgPath,
					PackageName: pkg.Name,
					PackageDir:  pkg.Dir,
					Name:        name,
				}

				importsSet := make(map[string]bool)
				qualifier := func(other *types.Package) string {
					if pkg.Types != nil && pkg.Types.Path() == other.Path() {
						return "" // Same package
					}
					importsSet[other.Path()] = true
					return other.Name()
				}

				// Extract methods
				for i := 0; i < iface.NumMethods(); i++ {
					method := iface.Method(i)
					if !method.Exported() {
						continue
					}

					methodInfo := a.extractMethodInfo(method, pkg, qualifier, ifaceInfo.Name)
					ifaceInfo.Methods = append(ifaceInfo.Methods, methodInfo)

					// Collect structs used in this method
					collectStructsFromType(method.Type(), structTypes)

					// Check for unexported types in signature
					if !ifaceInfo.HasUnexported {
						signature := method.Type().(*types.Signature)
						// Check params
						params := signature.Params()
						for i := 0; i < params.Len(); i++ {
							paramType := params.At(i).Type()
							if hasUnexportedTypesInType(paramType) {
								ifaceInfo.HasUnexported = true
								break
							}
						}
						// Check results
						if !ifaceInfo.HasUnexported {
							results := signature.Results()
							for i := 0; i < results.Len(); i++ {
								resultType := results.At(i).Type()
								if hasUnexportedTypesInType(resultType) {
									ifaceInfo.HasUnexported = true
									break
								}
							}
						}
					}
				}

				// Convert imports set to slice
				for imp := range importsSet {
					ifaceInfo.Imports = append(ifaceInfo.Imports, imp)
				}

				// Only add if it has methods (ignore empty interfaces)
				if len(ifaceInfo.Methods) > 0 {
					interfaces = append(interfaces, ifaceInfo)
				}
			}
		}
	}

	// Pass 2: Extract field info for collected structs
	for _, named := range structTypes {
		obj := named.Obj()
		pkg := obj.Pkg()
		s, ok := named.Underlying().(*types.Struct)
		if !ok {
			continue
		}

		// Find the package directory
		var pkgDir string
		for _, p := range pkgs {
			if pkg != nil && p.PkgPath == pkg.Path() {
				pkgDir = p.Dir
				break
			}
		}

		structInfo := StructInfo{
			PackagePath: pkg.Path(),
			PackageName: pkg.Name(),
			PackageDir:  pkgDir,
			Name:        obj.Name(),
		}

		// Extract fields
		for i := 0; i < s.NumFields(); i++ {
			field := s.Field(i)
			if !field.Exported() {
				continue
			}

			typeExpr := types.TypeString(field.Type(), nil)
			yamlKey := utils.ToSnakeCase(field.Name())

			structInfo.Fields = append(structInfo.Fields, FieldInfo{
				Name:     field.Name(),
				TypeExpr: typeExpr,
				YAMLKey:  yamlKey,
			})
		}

		structs = append(structs, structInfo)
	}

	return interfaces, structs, nil
}
