package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// DeferRelease rejects a release call outside a defer statement, a Lock or RLock that is not
// followed directly by the deferred matching unlock on the same receiver, and a cancel function
// that is not followed directly by `defer cancel()`.
//
// A release call (Unlock, RUnlock, Close, Rollback, Release, a cancel function) is allowed
// outside defer in a method named Close or Stop on a field of its receiver. A cancel function
// that the function returns or stores in a field is not deferred. A function literal passed to a
// Cleanup method (testing.T) counts as deferred.
func DeferRelease() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "deferrelease",
		Doc:  "reports a release call outside defer and a lock or cancel function without its deferred release",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range sourceFiles(pass, false) {
				releaseDefer(pass, file)
			}
			return nil, nil
		},
	}
}

// isReleaseMethod reports the methods that release a resource.
func isReleaseMethod(name string) bool {
	switch name {
	case "Unlock", "RUnlock", "Close", "Rollback", "Release":
		return true
	}
	return false
}

// unlockOf maps a lock method to the method that releases it.
func unlockOf(lock string) string {
	switch lock {
	case "Lock":
		return "Unlock"
	case "RLock":
		return "RUnlock"
	}
	return ""
}

// isCancelCtor reports a call of context.WithCancel, WithTimeout, WithDeadline or
// WithCancelCause.
func isCancelCtor(e ast.Expr) bool {
	sel, ok := methodCall(e)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "context" {
		return false
	}
	switch sel.Sel.Name {
	case "WithCancel", "WithTimeout", "WithDeadline", "WithCancelCause":
		return true
	}
	return false
}

// cancelVar returns the cancel function variable of `ctx, cancel := context.With...`.
func cancelVar(stmt ast.Stmt) (string, bool) {
	as, ok := stmt.(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 2 || len(as.Rhs) != 1 || !isCancelCtor(as.Rhs[0]) {
		return "", false
	}
	id, ok := as.Lhs[1].(*ast.Ident)
	if !ok || id.Name == "_" {
		return "", false
	}
	return id.Name, true
}

// releaseDefer reports the findings of one file. The cancel function names are collected from
// the whole file.
func releaseDefer(pass *analysis.Pass, file *ast.File) {
	cancels := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if st, ok := n.(ast.Stmt); ok {
			if name, ok := cancelVar(st); ok {
				cancels[name] = true
			}
		}
		return true
	})

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		owner := ownerName(fn)
		handedOut := handedOutNames(fn.Body)
		inDefer := 0
		var walk func(n ast.Node) bool
		walk = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.DeferStmt:
				inDefer++
				ast.Inspect(n.Call, walk)
				inDefer--
				return false
			case *ast.BlockStmt:
				checkList(pass, n.List, handedOut)
			case *ast.CaseClause:
				checkList(pass, n.Body, handedOut)
			case *ast.CommClause:
				checkList(pass, n.Body, handedOut)
			case *ast.CallExpr:
				if sel, ok := methodCall(n); ok && sel.Sel.Name == "Cleanup" {
					for _, a := range n.Args {
						if _, isLit := a.(*ast.FuncLit); isLit {
							inDefer++
							ast.Inspect(a, walk)
							inDefer--
						} else {
							ast.Inspect(a, walk)
						}
					}
					ast.Inspect(n.Fun, walk)
					return false
				}
				if inDefer > 0 {
					break
				}
				if sel, ok := methodCall(n); ok && isReleaseMethod(sel.Sel.Name) && !isOwnerField(sel.X, owner) {
					pass.Reportf(n.Pos(), "%s of %s outside defer: defer the release right after acquiring",
						sel.Sel.Name, types.ExprString(sel.X))
				}
				if id, ok := n.Fun.(*ast.Ident); ok && cancels[id.Name] {
					pass.Reportf(n.Pos(), "cancel function %s called outside defer: defer it right after it is created", id.Name)
				}
			}
			return true
		}
		ast.Inspect(fn.Body, walk)
	}
}

// ownerName returns the receiver name of a method named Close or Stop, else "".
func ownerName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) != 1 {
		return ""
	}
	if n := fn.Name.Name; n != "Close" && n != "Stop" {
		return ""
	}
	return fn.Recv.List[0].Names[0].Name
}

// isOwnerField reports a receiver expression of the form `<owner>.field...`.
func isOwnerField(recv ast.Expr, owner string) bool {
	if owner == "" {
		return false
	}
	sel, ok := recv.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	for {
		switch x := sel.X.(type) {
		case *ast.Ident:
			return x.Name == owner
		case *ast.SelectorExpr:
			sel = x
		default:
			return false
		}
	}
}

// handedOutNames returns the identifiers a function returns, assigns to a field or
// puts in a composite literal.
func handedOutNames(body *ast.BlockStmt) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			for _, r := range n.Results {
				if id, ok := r.(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					e = kv.Value
				}
				if id, ok := e.(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if _, ok := l.(*ast.SelectorExpr); !ok || i >= len(n.Rhs) {
					continue
				}
				if id, ok := n.Rhs[i].(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
		}
		return true
	})
	return out
}

// checkList checks the Lock, RLock and cancel function statements of one
// statement list.
func checkList(pass *analysis.Pass, list []ast.Stmt, handedOut map[string]bool) {
	for i, stmt := range list {
		next := ast.Stmt(nil)
		if i+1 < len(list) {
			next = list[i+1]
		}
		if name, ok := cancelVar(stmt); ok {
			if !deferCalls(next, nil, name, "") && !handedOut[name] {
				pass.Reportf(stmt.Pos(), "cancel function %s is not followed by defer %s(): add it on the next line", name, name)
			}
			continue
		}
		es, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		sel, ok := methodCall(es.X)
		if !ok || unlockOf(sel.Sel.Name) == "" {
			continue
		}
		recv, m := sel.X, sel.Sel.Name
		if !deferCalls(next, recv, "", unlockOf(m)) {
			text := types.ExprString(recv)
			pass.Reportf(es.Pos(), "%s of %s is not followed by defer %s: add defer %s.%s() on the next line",
				m, text, unlockOf(m), text, unlockOf(m))
		}
	}
}

// deferCalls reports whether stmt is `defer recv.method()` (method non-empty) or
// `defer name()`.
func deferCalls(stmt ast.Stmt, recv ast.Expr, name, method string) bool {
	d, ok := stmt.(*ast.DeferStmt)
	if !ok {
		return false
	}
	if method == "" {
		id, ok := d.Call.Fun.(*ast.Ident)
		return ok && id.Name == name && len(d.Call.Args) == 0
	}
	sel, ok := methodCall(d.Call)
	return ok && sel.Sel.Name == method && types.ExprString(sel.X) == types.ExprString(recv)
}
