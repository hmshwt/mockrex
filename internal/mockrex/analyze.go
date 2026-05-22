package mockrex

import (
	"fmt"
	"go/ast"
	"go/types"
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
	Name       string
	Params     []ParamInfo
	Results    []ParamInfo
	Signature  string
	IsVariadic bool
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
	Name     string // e.g. "ID", "Name"
	TypeExpr string // e.g. "string", "bool", "int"
	YAMLKey  string // snake_case version, e.g. "id", "name"
}

// AnalyzePackages analyzes loaded packages and extracts interface and struct information.
func AnalyzePackages(pkgs []*packages.Package) ([]InterfaceInfo, []StructInfo, error) {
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

					methodInfo := extractMethodInfo(method, pkg, qualifier)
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
			if p.PkgPath == pkg.Path() {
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

// extractMethodInfo extracts method information from a types.Func.
func extractMethodInfo(method *types.Func, pkg *packages.Package, qualifier types.Qualifier) MethodInfo {
	sig := method.Type().(*types.Signature)
	methodInfo := MethodInfo{
		Name:       method.Name(),
		Signature:  " " + types.TypeString(sig, qualifier),
		IsVariadic: sig.Variadic(),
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
			// types.TypeString for variadic param returns "[]T", we want "T"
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
	for i := 0; i < results.Len(); i++ {
		result := results.At(i)
		name := result.Name()
		if name == "" {
			name = fmt.Sprintf("ret%d", i)
		}
		methodInfo.Results = append(methodInfo.Results, ParamInfo{
			Name:     name,
			TypeExpr: types.TypeString(result.Type(), qualifier),
		})
	}

	return methodInfo
}

// hasUnexportedTypesInType checks if a type contains unexported types.
func hasUnexportedTypesInType(typ types.Type) bool {
	switch t := typ.(type) {
	case *types.Named:
		// Check if the type name starts with lowercase (unexported)
		obj := t.Obj()
		if obj == nil {
			return false
		}
		name := obj.Name()
		// Skip basic types like error, any, etc.
		if isBasicType(name) || name == "error" || name == "any" {
			return false
		}
		// Check if first character is lowercase
		if len(name) > 0 {
			firstChar := name[0]
			return firstChar >= 'a' && firstChar <= 'z'
		}
		return false
	case *types.Pointer:
		return hasUnexportedTypesInType(t.Elem())
	case *types.Slice:
		return hasUnexportedTypesInType(t.Elem())
	case *types.Array:
		return hasUnexportedTypesInType(t.Elem())
	}
	return false
}

// collectStructsFromType recursively finds all named struct types within a type.
func collectStructsFromType(typ types.Type, structTypes map[string]*types.Named) {
	switch t := typ.(type) {
	case *types.Named:
		// Check if it's a struct
		if _, ok := t.Underlying().(*types.Struct); ok {
			// Skip if unexported or basic type (like error)
			if !t.Obj().Exported() || t.Obj().Name() == "error" {
				return
			}
			key := t.Obj().Pkg().Path() + "." + t.Obj().Name()
			structTypes[key] = t
		}
		// Also check underlying types for nested structs?
		// No, the spec says "referenced in port methods", so we only care about the top-level named types
		// that appear in the signature.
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
		// Recurse into params and results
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

// toSnakeCase converts a CamelCase string to snake_case.
func toSnakeCase(s string) string {
	var result []rune
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			// Check if previous rune is lowercase or next rune is lowercase
			if len(result) > 0 {
				prev := result[len(result)-1]
				if prev >= 'a' && prev <= 'z' {
					result = append(result, '_')
				} else if i+1 < len(s) {
					next := s[i+1]
					if next >= 'a' && next <= 'z' {
						result = append(result, '_')
					}
				}
			}
		}
		result = append(result, r)
	}
	return strings.ToLower(string(result))
}

// isBasicType checks if a type expression is a Go basic type.
func isBasicType(typeExpr string) bool {
	basicTypes := []string{
		"string", "bool", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"float32", "float64", "complex64", "complex128",
		"error", "context.Context", "any", "interface{}",
	}

	for _, bt := range basicTypes {
		if typeExpr == bt || strings.HasPrefix(typeExpr, bt+"|") {
			return true
		}
	}

	// Check for pointers to basic types
	cleanType := strings.TrimPrefix(typeExpr, "*")
	for _, bt := range basicTypes {
		if cleanType == bt {
			return true
		}
	}

	return false
}

// FindInterfaceInAST finds an interface declaration in a package's AST.
// This is used for testing to verify interface detection.
func FindInterfaceInAST(pkg *packages.Package, ifaceName string) (ast.Expr, bool) {
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				if spec.Name.Name == ifaceName {
					if ifaceType, ok := spec.Type.(*ast.InterfaceType); ok {
						return ifaceType != nil
					}
				}
			}
			return true
		})
	}
	return nil, false
}
