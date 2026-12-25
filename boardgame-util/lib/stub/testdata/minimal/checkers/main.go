package checkers

import (
	"errors"
	"reflect"
	"strings"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/base"
	"github.com/jkomoros/boardgame/moves"
)

/*

Call the code generation for readers and enums here, so "go generate" will generate code correctly.

*/
//go:generate boardgame-util codegen

type gameDelegate struct {
	base.GameDelegate
}

// delegateName is this package's name, which NewGameManager requires Name()
// to return. It is computed once, when the package is initialized, so that
// managers created concurrently read it without racing.
var delegateName = func() string {
	pathPieces := strings.Split(reflect.TypeFor[gameDelegate]().PkgPath(), "/")
	return pathPieces[len(pathPieces)-1]
}()

func (g *gameDelegate) Name() string {
	return delegateName
}

func (g *gameDelegate) ConfigureMoves() []boardgame.MoveConfig {

	auto := moves.NewAutoConfigurer(g)

	return moves.Combine(

		moves.Add(
			auto.MustConfig(new(moves.NoOp),
				moves.WithMoveName("Example No Op Move"),
				moves.WithHelpText("This move is an example that is always legal and does nothing. It exists to show how to return moves and make sure 'go test' works from the beginning, but you should remove it."),
			),
		),
	)

}

func (g *gameDelegate) GameStateConstructor() boardgame.ConfigurableSubState {
	return new(gameState)
}

func (g *gameDelegate) PlayerStateConstructor(index boardgame.PlayerIndex) boardgame.ConfigurableSubState {
	return new(playerState)
}

func (g *gameDelegate) DistributeComponentToStarterStack(state boardgame.ImmutableState, c boardgame.Component) (boardgame.ImmutableStack, error) {

	return nil, errors.New("Not yet implemented")

}

// NewDelegate is the primary entrypoint to the package. It implements a
// boardgame.GameDelegate that configures a game of checkers
func NewDelegate() boardgame.GameDelegate {
	return &gameDelegate{}
}
