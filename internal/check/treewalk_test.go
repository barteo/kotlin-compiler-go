package check

import (
	"reflect"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// cyclicFun returns fun f() { return x }, whose return points back to f
// (Jump.Target), as the parser's labels leave it.
func cyclicFun() (*syntax.FunDecl, *syntax.Jump) {
	ret := &syntax.Jump{Kind: syntax.RETURN, X: &syntax.Ident{Name: "x"}}
	ret.P = syntax.Pos{Line: 1, Col: 11}
	f := &syntax.FunDecl{Name: "f", P: syntax.Pos{Line: 1, Col: 1}, Body: &syntax.Block{Stmts: []syntax.Stmt{&syntax.ExprStmt{X: ret}}}}
	ret.Target = f
	return f, ret
}

// TestSetPosCycle checks that setPos, which the parcelize plugin's
// members are written with, ends on a tree that points back to a node
// around it, and still sets each position.
func TestSetPosCycle(t *testing.T) {
	f, ret := cyclicFun()
	p := syntax.Pos{Line: 7, Col: 3}
	setPos(reflect.ValueOf([]syntax.Decl{f}), p, map[uintptr]bool{})
	if f.P != p || ret.P != p {
		t.Errorf("positions %v and %v, want %v", f.P, ret.P, p)
	}
}

// TestReplaceIdentsCycle checks that replaceIdents, which the plugins'
// bodies are written with, ends on such a tree, and still replaces the
// names.
func TestReplaceIdentsCycle(t *testing.T) {
	f, ret := cyclicFun()
	y := &syntax.Ident{Name: "y"}
	replaceIdents(reflect.ValueOf(f), map[string]syntax.Expr{"x": y})
	if ret.X != y {
		t.Errorf("return value %#v, want y", ret.X)
	}
}
