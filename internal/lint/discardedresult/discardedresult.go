package discardedresult

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{
	Name:     "discardedresult",
	Doc:      "reports calls to functions of the same module whose results, other than errors, are discarded",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	inspection, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok {
		return nil, nil
	}

	inspection.Preorder([]ast.Node{(*ast.ExprStmt)(nil)}, func(node ast.Node) {
		statement, isStatement := node.(*ast.ExprStmt)
		if !isStatement {
			return
		}

		call, isCall := statement.X.(*ast.CallExpr)
		if !isCall {
			return
		}

		if !isOwnFunction(pass, call) {
			return
		}

		if !discardsNonError(pass, call) {
			return
		}

		pass.Reportf(call.Pos(), "discarded result of %s", types.ExprString(call.Fun))
	})

	return nil, nil
}

func isOwnFunction(pass *analysis.Pass, call *ast.CallExpr) bool {
	function, isFunction := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !isFunction {
		return false
	}

	if function.Pkg() == nil {
		return false
	}

	return moduleOf(function.Pkg().Path()) == moduleOf(pass.Pkg.Path())
}

func moduleOf(packagePath string) string {
	module, _, _ := strings.Cut(packagePath, "/")

	return module
}

func discardsNonError(pass *analysis.Pass, call *ast.CallExpr) bool {
	typeAndValue, known := pass.TypesInfo.Types[call]
	if !known {
		return false
	}

	if typeAndValue.IsVoid() {
		return false
	}

	errorType := types.Universe.Lookup("error").Type()

	tuple, isTuple := typeAndValue.Type.(*types.Tuple)
	if !isTuple {
		return !types.Identical(typeAndValue.Type, errorType)
	}

	for result := range tuple.Variables() {
		if !types.Identical(result.Type(), errorType) {
			return true
		}
	}

	return false
}
