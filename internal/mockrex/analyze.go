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
	HasUnexported bool // true if any method uses unexported types
}

// MethodInfo holds information about a method.
type MethodInfo struct {
	Name      string
	Params    []ParamInfo
	Results   []ParamInfo
	Signature string
}

// ParamInfo holds information about a parameter or return value.
type ParamInfo struct {
	Name     string
	TypeExpr string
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

	// Pass 1: Find all interfaces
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

				// Extract methods
				for i := 0; i < iface.NumMethods(); i++ {
					method := iface.Method(i)
					if !method.Exported() {
						continue
					}

					methodInfo := extractMethodInfo(method, pkg)
					ifaceInfo.Methods = append(ifaceInfo.Methods, methodInfo)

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

				// Only add if it has methods (ignore empty interfaces)
				if len(ifaceInfo.Methods) > 0 {
					interfaces = append(interfaces, ifaceInfo)
				}
			}
		}
	}

	// Pass 2: Find structs used in port method signatures
	structSet := make(map[string]StructInfo)
	for _, ifaceInfo := range interfaces {
		for _, method := range ifaceInfo.Methods {
			// Check params and results for struct types
			for _, param := range method.Params {
				if structInfo := extractStructIfNamed(param.TypeExpr, ifaceInfo.PackagePath, ifaceInfo.PackageDir); structInfo != nil {
					key := ifaceInfo.PackagePath + "." + structInfo.Name
					// Only add if not already present
					if _, exists := structSet[key]; !exists {
						structSet[key] = *structInfo
					}
				}
			}
			for _, result := range method.Results {
				if structInfo := extractStructIfNamed(result.TypeExpr, ifaceInfo.PackagePath, ifaceInfo.PackageDir); structInfo != nil {
					key := ifaceInfo.PackagePath + "." + structInfo.Name
					// Only add if not already present
					if _, exists := structSet[key]; !exists {
						structSet[key] = *structInfo
					}
				}
			}
		}
	}

	// Extract struct fields from the actual definitions
	for key, structInfo := range structSet {
		// Find the package that contains this struct
		for _, pkg := range pkgs {
			if pkg.PkgPath == structInfo.PackagePath {
				structInfo.Fields = extractStructFields(pkg, structInfo.Name)
				structSet[key] = structInfo
				break
			}
		}
	}

	for _, s := range structSet {
		structs = append(structs, s)
	}

	return interfaces, structs, nil
}

// extractMethodInfo extracts method information from a types.Func.
func extractMethodInfo(method *types.Func, pkg *packages.Package) MethodInfo {
	sig := method.Type().(*types.Signature)
	methodInfo := MethodInfo{
		Name:      method.Name(),
		Signature: " " + types.TypeString(sig, nil),
	}

	// Extract params
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		param := params.At(i)
		name := param.Name()
		if name == "" {
			name = fmt.Sprintf("arg%d", i)
		}
		methodInfo.Params = append(methodInfo.Params, ParamInfo{
			Name:     name,
			TypeExpr: types.TypeString(param.Type(), nil),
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
			TypeExpr: types.TypeString(result.Type(), nil),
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

// extractStructIfNamed attempts to extract struct info from a type expression.
// Handles both simple names like "User" and fully qualified names like "github.com/.../entity.User".
func extractStructIfNamed(typeExpr, pkgPath, pkgDir string) *StructInfo {
	// Skip basic types
	if isBasicType(typeExpr) {
		return nil
	}

	// Clean up the type expression
	cleanType := strings.TrimPrefix(typeExpr, "*")
	cleanType = strings.TrimPrefix(cleanType, "[]")
	cleanType = strings.TrimPrefix(cleanType, "[")

	// Handle fully qualified names like "github.com/.../entity.User"
	if strings.Contains(cleanType, "/") {
		parts := strings.Split(cleanType, ".")
		if len(parts) > 0 {
			typeName := parts[len(parts)-1]

			// Extract package name from full path
			// e.g., "github.com/.../internal/entity" -> "entity"
			pathParts := strings.Split(cleanType, ".")
			packageName := "unknown"
			for i, part := range pathParts {
				if i == len(pathParts)-1 {
					break
				}
				if part == "internal" || part == "pkg" {
					if i+1 < len(pathParts) {
						packageName = pathParts[i+1]
						break
					}
				}
			}

			return &StructInfo{
				PackagePath: strings.Join(parts[:len(parts)-1], "."),
				PackageName: packageName,
				PackageDir:  pkgDir,
				Name:        typeName,
				Fields:      []FieldInfo{}, // Fields will be populated in Phase 2
			}
		}
	}

	// Handle simple package.Type format
	parts := strings.Split(cleanType, ".")
	if len(parts) == 2 {
		pkgName := parts[0]
		typeName := parts[1]

		return &StructInfo{
			PackagePath: pkgPath,
			PackageName: pkgName,
			PackageDir:  pkgDir,
			Name:        typeName,
			Fields:      []FieldInfo{}, // Fields will be populated in Phase 2
		}
	}

	return nil
}

// extractStructFields extracts field information from a struct definition in the package.
func extractStructFields(pkg *packages.Package, structName string) []FieldInfo {
	var fields []FieldInfo

	// Search through all syntax files in the package
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok && spec.Name.Name == structName {
				if structType, ok := spec.Type.(*ast.StructType); ok {
					// Extract fields from the struct
					for _, field := range structType.Fields.List {
						// Skip unexported fields
						if len(field.Names) == 0 {
							// Anonymous field - skip for now
							continue
						}

						for _, fieldName := range field.Names {
							if !fieldName.IsExported() {
								continue // Skip unexported fields
							}

							// Get the type expression
							// Get the type expression - use AST if type info is not available
								var typeExpr string
								if pkg.TypesInfo != nil && pkg.TypesInfo.Types != nil {
									if typeAndValue, ok := pkg.TypesInfo.Types[field.Type]; ok && typeAndValue.Type != nil {
										typeExpr = types.TypeString(typeAndValue.Type, nil)
									}
								}

								// Fallback to AST-based type string
								if typeExpr == "" {
									typeExpr = types.ExprString(field.Type)
								}

							// Generate YAML key (snake_case version)
							yamlKey := toSnakeCase(fieldName.Name)

							fields = append(fields, FieldInfo{
								Name:     fieldName.Name,
								TypeExpr: typeExpr,
								YAMLKey:  yamlKey,
							})
						}
					}
					return false // Stop traversing this branch
				}
			}
			return true
		})
	}

	return fields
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
