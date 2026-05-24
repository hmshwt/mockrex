package mockrex

import (
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// InterfaceInfo holds information about a discovered interface.
type InterfaceInfo struct {
	PackagePath   string
	PackageName   string
	PackageDir    string
	Name          string
	Methods       []MethodInfo
	HasUnexported bool     // true if any method uses unexported types
	Imports       []string // import paths needed for this interface
}

// MethodInfo holds information about a method.
type MethodInfo struct {
	Name            string
	QualifiedName   string // "Interface.Method"
	Params          []ParamInfo
	Results         []ParamInfo
	ReturnTypes     []string // Type expressions of results
	BuilderCategory string   // populated if first return is a known fixture type
	HasErrorReturn  bool
	IsVoid          bool
	Signature       string
	IsVariadic      bool
}

// ParamInfo holds information about a parameter or return value.
type ParamInfo struct {
	Name       string
	TypeExpr   string
	IsVariadic bool
}

// StructInfo holds information about a discovered struct.
type StructInfo struct {
	PackagePath string
	PackageName string
	PackageDir  string
	Name        string
	Fields      []FieldInfo
}

// FieldInfo holds information about a struct field.
type FieldInfo struct {
	Name     string  // e.g. "ID", "Name"
	TypeExpr string  // e.g. "string", "bool", "int"
	YAMLKey  string  // snake_case version, e.g. "id", "name"
}

// Analyzer holds the configuration for the analysis pass.
type Analyzer struct {
	Config *Config
}

// NewAnalyzer creates a new Analyzer.
func NewAnalyzer(cfg *Config) *Analyzer {
	return &Analyzer{Config: cfg}
}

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

	a := NewAnalyzer(cfg)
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
			yamlKey := toSnakeCase(field.Name())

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

func (a *Analyzer) extractMethodInfo(method *types.Func, pkg *packages.Package, qualifier types.Qualifier, ifaceName string) MethodInfo {
	sig := method.Type().(*types.Signature)
	methodInfo := MethodInfo{
		Name:          method.Name(),
		QualifiedName: ifaceName + "." + method.Name(),
		Signature:     " " + types.TypeString(sig, qualifier),
		IsVariadic:    sig.Variadic(),
	}

	// Extract params
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		param := params.At(i)
		name := param.Name()
		if name == "" {
			name = fmt.Sprintf("arg%d", i)
		}

		isVariadic := sig.Variadic() && i == params.Len()-1
		typeExpr := types.TypeString(param.Type(), qualifier)
		if isVariadic {
			if slice, ok := param.Type().(*types.Slice); ok {
				typeExpr = types.TypeString(slice.Elem(), qualifier)
			}
		}

		methodInfo.Params = append(methodInfo.Params, ParamInfo{
			Name:       name,
			TypeExpr:   typeExpr,
			IsVariadic: isVariadic,
		})
	}

	// Extract results
	results := sig.Results()
	methodInfo.IsVoid = results.Len() == 0
	for i := 0; i < results.Len(); i++ {
		result := results.At(i)
		typeExpr := types.TypeString(result.Type(), qualifier)
		methodInfo.ReturnTypes = append(methodInfo.ReturnTypes, typeExpr)
		
		name := result.Name()
		if name == "" {
			name = fmt.Sprintf("ret%d", i)
		}
		methodInfo.Results = append(methodInfo.Results, ParamInfo{
			Name:     name,
			TypeExpr: typeExpr,
		})
	}

	if results.Len() > 0 {
		last := results.At(results.Len() - 1)
		methodInfo.HasErrorReturn = types.TypeString(last.Type(), nil) == "error"
		
		// If first return is an entity, try to resolve fixture category
		first := results.At(0)
		firstType := types.TypeString(first.Type(), nil)
		if cat, ok := a.ResolveFixtureCategory(firstType); ok {
			methodInfo.BuilderCategory = cat
		}
	}

	return methodInfo
}

func collectStructsFromType(typ types.Type, structTypes map[string]*types.Named) {
	switch t := typ.(type) {
	case *types.Named:
		if _, ok := t.Underlying().(*types.Struct); ok {
			if !t.Obj().Exported() || t.Obj().Name() == "error" {
				return
			}
			key := t.Obj().Pkg().Path() + "." + t.Obj().Name()
			structTypes[key] = t
		}
	case *types.Pointer:
		collectStructsFromType(t.Elem(), structTypes)
	case *types.Slice:
		collectStructsFromType(t.Elem(), structTypes)
	case *types.Array:
		collectStructsFromType(t.Elem(), structTypes)
	case *types.Map:
		collectStructsFromType(t.Key(), structTypes)
		collectStructsFromType(t.Elem(), structTypes)
	case *types.Chan:
		collectStructsFromType(t.Elem(), structTypes)
	case *types.Signature:
		params := t.Params()
		for i := 0; i < params.Len(); i++ {
			collectStructsFromType(params.At(i).Type(), structTypes)
		}
		results := t.Results()
		for i := 0; i < results.Len(); i++ {
			collectStructsFromType(results.At(i).Type(), structTypes)
		}
	}
}

func hasUnexportedTypesInType(typ types.Type) bool {
	switch t := typ.(type) {
	case *types.Named:
		if t.Obj().Name() == "error" {
			return false
		}
		if !t.Obj().Exported() {
			return true
		}
		return hasUnexportedTypesInType(t.Underlying())
	case *types.Pointer:
		return hasUnexportedTypesInType(t.Elem())
	case *types.Slice:
		return hasUnexportedTypesInType(t.Elem())
	case *types.Map:
		return hasUnexportedTypesInType(t.Key()) || hasUnexportedTypesInType(t.Elem())
	case *types.Struct:
		for i := 0; i < t.NumFields(); i++ {
			if hasUnexportedTypesInType(t.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}
// toSnakeCase converts a CamelCase string to snake_case.
func toSnakeCase(s string) string {
	var result []rune
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			// Add underscore before uppercase if it's not the first letter
			// and either the previous or next character is lowercase.
			// This handles acronyms like ID -> id.
			prevLower := (i > 0 && s[i-1] >= 'a' && s[i-1] <= 'z')
			nextLower := (i+1 < len(s) && s[i+1] >= 'a' && s[i+1] <= 'z')
			
			if prevLower || nextLower {
				result = append(result, '_')
			}
		}
		result = append(result, rune(strings.ToLower(string(r))[0]))
	}
	return string(result)
}

