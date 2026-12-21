package debuganimations

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestDefaultNumPlayersIsOverridden pins that the delegate declares its own
// DefaultNumPlayers, the name the framework calls. A misspelled method
// (DefaultNumPlayeres) once compiled fine and left the base delegate's
// default in force.
func TestDefaultNumPlayersIsOverridden(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing main.go: %v", err)
	}
	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name.Name != "DefaultNumPlayers" {
			continue
		}
		if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
			if ident, ok := star.X.(*ast.Ident); ok && ident.Name == "gameDelegate" {
				found = true
			}
		}
	}
	if !found {
		t.Error("main.go declares no (*gameDelegate).DefaultNumPlayers")
	}
	if got := NewDelegate().DefaultNumPlayers(); got != 2 {
		t.Errorf("DefaultNumPlayers() = %d, want 2", got)
	}
}
