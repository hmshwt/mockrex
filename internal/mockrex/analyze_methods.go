package mockrex

import (
	"fmt"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// extractMethodInfo extracts detailed information about a single method.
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
