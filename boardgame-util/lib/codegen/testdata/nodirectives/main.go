// Package nodirectives has the go:generate line a game package starts with,
// but nothing annotated for codegen yet: no struct and no const block carries
// the magic comment, in either a normal or a test file.
package nodirectives

//go:generate boardgame-util codegen

type gameState struct {
	Count int
}

const (
	colorRed = iota
	colorBlue
)

var _ = gameState{Count: colorRed + colorBlue}
