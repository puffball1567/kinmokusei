package parser

import (
	"testing"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func TestMapLiteralSyntax(t *testing.T) {
	t.Parallel()
	program, n := parseSource(t, `function f():void{
 const a:Map<string,int>={x:1,"y-z":2,};
 const b=Map<int,string>{-3:"three",+4:"four",};
 const c=Codes{ok:200};
}`)
	if n != 0 {
		t.Fatalf("got %d parser diagnostics", n)
	}
	body := program.Declarations[0].(*ast.FunctionDecl).Body.Statements
	a := body[0].(*ast.VariableDecl).Value.(*ast.ObjectLiteralExpr)
	if len(a.Fields) != 2 || a.Fields[0].Name != "x" || a.Fields[0].Key != nil || a.Fields[1].Key.(*ast.LiteralExpr).Text != `"y-z"` {
		t.Fatalf("unexpected contextual fields: %#v", a.Fields)
	}
	b := body[1].(*ast.VariableDecl).Value.(*ast.GoCompositeLiteralExpr)
	if b.Type.Name != "Map" || len(b.Type.GenericArguments) != 2 || len(b.Fields) != 2 || b.Fields[0].Key.(*ast.UnaryExpr).Operator != "-" || b.Fields[1].Key.(*ast.UnaryExpr).Operator != "+" {
		t.Fatalf("unexpected typed literal: %#v", b)
	}
	c := body[2].(*ast.VariableDecl).Value.(*ast.GoCompositeLiteralExpr)
	if c.Type.Name != "Codes" || len(c.Fields) != 1 || c.Fields[0].Name != "ok" {
		t.Fatalf("unexpected named literal: %#v", c)
	}
}

func TestMapLiteralComputedKeySyntax(t *testing.T) {
	t.Parallel()
	program, n := parseSource(t, `function f(k:string):void {
		const scores:Map<string,int>={k:1,[k]:2,[k+"!"]:3};
		const grid=Map<[2]int,int>{[[1,2]]:4};
	}`)
	if n != 0 {
		t.Fatalf("got %d parser diagnostics", n)
	}
	body := program.Declarations[0].(*ast.FunctionDecl).Body.Statements
	fields := body[0].(*ast.VariableDecl).Value.(*ast.ObjectLiteralExpr).Fields
	if fields[0].Key != nil || fields[1].Key.(*ast.IdentifierExpr).Name != "k" || fields[2].Key.(*ast.BinaryExpr).Operator != "+" {
		t.Fatalf("unexpected computed fields: %#v", fields)
	}
	grid := body[1].(*ast.VariableDecl).Value.(*ast.GoCompositeLiteralExpr)
	if len(grid.Fields[0].Key.(*ast.ArrayLiteralExpr).Elements) != 2 {
		t.Fatalf("unexpected array key: %#v", grid.Fields[0])
	}
}

func TestMapLiteralMalformedKeys(t *testing.T) {
	t.Parallel()
	for _, fields := range []string{`-:1`, `+key:2`, `"x" 1`, `1:`, `1:2,,`, `[]:1`, `[key:1`, `[key]1`, `[a,b]:1`, `key():1`} {
		for _, prefix := range []string{"const x:Map<int,int>=", "const x=Map<int,int>"} {
			if _, n := parseSource(t, "function main():void{"+prefix+"{"+fields+"};}"); n == 0 {
				t.Errorf("accepted %s{%s}", prefix, fields)
			}
		}
	}
}
