package mockrex

import (
	"go/types"

	"golang.org/x/tools/go/packages"

	"github.com/hmshwt/mockrex/internal/mockrex/utils"
)

// collectStructsFromType recursively collects struct types from a given type.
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

// hasUnexportedTypesInType recursively checks if a type contains unexported types.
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

// extractStructFieldInfo extracts field information from a struct and converts to StructInfo.
func extractStructFieldInfo(named *types.Named, pkgs []*packages.Package) StructInfo {
	obj := named.Obj()
	pkg := obj.Pkg()
	s, ok := named.Underlying().(*types.Struct)
	if !ok {
		return StructInfo{}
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

	return structInfo
}
