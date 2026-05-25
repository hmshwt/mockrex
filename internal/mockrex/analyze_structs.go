package mockrex

import (
	"go/types"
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
