package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Forbidden is a function a test must not call.
type Forbidden struct {
	// Func is the function as types.Func.FullName prints it, without type parameters.
	Func string `json:"func"`
	// Message says what to do instead.
	Message string `json:"message"`
}

const (
	environmentAdvice = "changes the environment of the test process: pass the value as an argument or field, or set cmd.Env of a subprocess"
	directoryAdvice   = "changes the working directory of the test process: pass the directory as an argument, or set cmd.Dir of a subprocess"
	loggerAdvice      = "changes the default logger of the test process: pass a logger as an argument"
)

// GlobalState reports changes of process-wide state in test files: calls that change the
// environment, the working directory or the default logger, calls of the forbid functions, and
// writes to package variables. The bodies of init and of functions and function literals
// taking a *testing.M are not checked.
func GlobalState(forbid []Forbidden) *analysis.Analyzer {
	messages := make(map[string]string, len(forbid))
	for _, f := range forbid {
		messages[f.Func] = f.Message
	}
	return &analysis.Analyzer{
		Name: "globalstate",
		Doc:  "reports changes of global state in tests",
		Run: func(pass *analysis.Pass) (any, error) {
			c := &globalState{pass: pass, forbid: messages}
			for _, file := range pass.Files {
				if !strings.HasSuffix(pass.Fset.File(file.FileStart).Name(), "_test.go") || ast.IsGenerated(file) {
					continue
				}
				for _, decl := range file.Decls {
					if fn, ok := decl.(*ast.FuncDecl); ok && c.isSetup(fn) {
						continue
					}
					ast.Inspect(decl, c.inspect)
				}
			}
			return nil, nil
		},
	}
}

type globalState struct {
	pass   *analysis.Pass
	forbid map[string]string
}

// isSetup reports whether fn is init or takes a *testing.M.
func (c *globalState) isSetup(fn *ast.FuncDecl) bool {
	return fn.Recv == nil && fn.Name.Name == "init" || c.takesM(fn.Type)
}

// takesM reports whether a function of type fn takes a *testing.M.
func (c *globalState) takesM(fn *ast.FuncType) bool {
	for _, field := range fn.Params.List {
		ptr, ok := types.Unalias(c.pass.TypesInfo.TypeOf(field.Type)).(*types.Pointer)
		if !ok {
			continue
		}
		named, ok := types.Unalias(ptr.Elem()).(*types.Named)
		if ok && named.Obj().Name() == "M" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "testing" {
			return true
		}
	}
	return false
}

func (c *globalState) inspect(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncLit:
		return !c.takesM(n.Type)
	case *ast.CallExpr:
		c.call(n)
	case *ast.AssignStmt:
		// := only declares or reuses variables of its own scope.
		if n.Tok != token.DEFINE {
			for _, lhs := range n.Lhs {
				c.write(lhs)
			}
		}
	case *ast.IncDecStmt:
		c.write(n.X)
	case *ast.RangeStmt:
		if n.Tok == token.ASSIGN {
			c.write(n.Key)
			c.write(n.Value)
		}
	}
	return true
}

func (c *globalState) call(call *ast.CallExpr) {
	switch callee := typeutil.Callee(c.pass.TypesInfo, call).(type) {
	case *types.Builtin:
		if (callee.Name() == "delete" || callee.Name() == "clear") && len(call.Args) > 0 {
			c.write(call.Args[0])
		}
	case *types.Func:
		name := withoutTypeParams(callee.Origin().FullName())
		if message, ok := c.forbid[name]; ok {
			c.pass.Reportf(call.Pos(), "call of %s: %s", name, message)
			return
		}
		switch name {
		case "os.Setenv", "os.Unsetenv", "os.Clearenv":
			c.pass.Reportf(call.Pos(), "%s %s", name, environmentAdvice)
		case "os.Chdir":
			c.pass.Reportf(call.Pos(), "%s %s", name, directoryAdvice)
		case "log/slog.SetDefault", "log/slog.SetLogLoggerLevel", "log.SetOutput", "log.SetFlags", "log.SetPrefix":
			c.pass.Reportf(call.Pos(), "%s %s", name, loggerAdvice)
		case "(*log.Logger).SetOutput", "(*log.Logger).SetFlags", "(*log.Logger).SetPrefix":
			if c.onDefaultLogger(call) {
				c.pass.Reportf(call.Pos(), "log.Default().%s %s", callee.Name(), loggerAdvice)
			}
		default:
			c.testingCall(call, callee)
		}
	}
}

// onDefaultLogger reports whether call is a method call on the result of log.Default().
func (c *globalState) onDefaultLogger(call *ast.CallExpr) bool {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	receiver, ok := ast.Unparen(selector.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := typeutil.Callee(c.pass.TypesInfo, receiver).(*types.Func)
	return ok && fn.FullName() == "log.Default"
}

// testingCall reports Setenv and Chdir of testing.T, B, F and TB.
func (c *globalState) testingCall(call *ast.CallExpr, fn *types.Func) {
	if fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Signature().Recv() == nil {
		return
	}
	switch fn.Name() {
	case "Setenv":
		c.pass.Reportf(call.Pos(), "testing Setenv %s", environmentAdvice)
	case "Chdir":
		c.pass.Reportf(call.Pos(), "testing Chdir %s", directoryAdvice)
	}
}

// write reports e if writing to it changes a package variable.
func (c *globalState) write(e ast.Expr) {
	v := c.packageVar(e)
	if v == nil {
		return
	}
	name := v.Name()
	if v.Pkg() != c.pass.Pkg {
		name = v.Pkg().Name() + "." + name
	}
	c.pass.Reportf(e.Pos(), "write to package variable %s: pass the value as an argument or field", name)
}

// packageVar returns the package variable e is, or is a field, element or pointee of. It does
// not follow pointers held in local variables.
func (c *globalState) packageVar(e ast.Expr) *types.Var {
	switch e := e.(type) {
	case *ast.Ident:
		v, ok := c.pass.TypesInfo.Uses[e].(*types.Var)
		if ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
			return v
		}
	case *ast.SelectorExpr:
		if selection, ok := c.pass.TypesInfo.Selections[e]; ok {
			if selection.Kind() == types.FieldVal {
				return c.packageVar(e.X)
			}
			return nil
		}
		// A qualified identifier: pkg.Name.
		return c.packageVar(e.Sel)
	case *ast.ParenExpr:
		return c.packageVar(e.X)
	case *ast.IndexExpr:
		return c.packageVar(e.X)
	case *ast.SliceExpr:
		return c.packageVar(e.X)
	case *ast.StarExpr:
		return c.packageVar(e.X)
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return c.packageVar(e.X)
		}
	case *ast.TypeAssertExpr:
		return c.packageVar(e.X)
	}
	return nil
}

// withoutTypeParams turns "(*p.T[K, V]).M" into "(*p.T).M".
func withoutTypeParams(name string) string {
	open := strings.IndexByte(name, '[')
	end := strings.LastIndexByte(name, ']')
	if open < 0 || end < open {
		return name
	}
	return name[:open] + name[end+1:]
}
