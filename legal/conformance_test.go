package legal_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/enum"
	blackjackgame "github.com/jkomoros/boardgame/examples/blackjack"
	"github.com/jkomoros/boardgame/examples/checkers"
	memorygame "github.com/jkomoros/boardgame/examples/memory"
	"github.com/jkomoros/boardgame/internal/countsgame"
	"github.com/jkomoros/boardgame/legal"
	storagememory "github.com/jkomoros/boardgame/storage/memory"
)

/*
Fixture decision (see task-4-report.md for the full writeup): the design
spec's conformance corpus (§6, §9) is meant to be checked against real named
state fixtures, and the brief's suggestion was "the core test game" —
package boardgame's own unexported _test.go fixture (main_test.go's
testGameState/newTestGame machinery). That's not reachable from this
package: it's unexported, and package legal is a separate package from
package boardgame, so no amount of internal-vs-external test file placement
changes that (Go's export boundary is per-package, not per-file).

Rather than hand-build a brand-new minimal fixture game (which would need
its own boardgame:codegen Reader() boilerplate, since this package can't
reach package boardgame's unexported getDefaultReader either), this file
reuses two existing, fully-codegen'd example games as the standing
conformance fixture: examples/memory (HiddenCards/VisibleCards mirrored
SizedStacks, player.CardsLeftToReveal int, player.PlayerInactive bool,
game.NumCards int — covers legal.PropAtLeast/legal.PropCompare/legal.PlayerBool/
legal.ComponentPresentAt/legal.MayMoveTo/legal.MayMoveToSlot) and examples/checkers
(Spaces SizedStack keyed by an enum — covers legal.ComponentPresentAtKey).
Both are already NewDelegate()-constructible with real Reader()
implementations; constraints/constraints_test.go established the precedent
of importing an example game from an external test package for exactly
this reason. Later tasks' conformance corpora (quantifiers, custom
predicates, etc.) can extend this fixture set the same way.
*/

// legalFixture bundles what a conformance/catalog test needs to build a
// Context: a real state, an optional move (nil exercises the "no move
// provided" Unknown path), and the chest backing that state.
type legalFixture struct {
	state boardgame.ImmutableState
	move  boardgame.Move
	chest *boardgame.ComponentChest
}

// context builds a legal.Context from the fixture for the given proposer.
func (f legalFixture) context(proposer boardgame.PlayerIndex) legal.Context {
	return legal.Context{
		State:               f.state,
		Move:                f.move,
		ProposerPlayerIndex: proposer,
		Chest:               f.chest,
	}
}

// newCountsGame builds a fresh countsgame: the fixture for predicates over
// enum-keyed boards and count vectors, which no example game has.
func newCountsGame(t *testing.T) (*boardgame.Game, boardgame.State) {
	t.Helper()
	manager, err := boardgame.NewGameManager(countsgame.NewDelegate(), storagememory.NewStorageManager())
	if err != nil {
		t.Fatalf("legal: building countsgame fixture manager: %v", err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatalf("legal: building countsgame fixture game: %v", err)
	}
	state, ok := game.CurrentState().(boardgame.State)
	if !ok {
		t.Fatalf("legal: countsgame fixture CurrentState() was not mutable")
	}
	return game, state
}

func newMemoryGame(t *testing.T) (*boardgame.Game, boardgame.State) {
	t.Helper()
	manager, err := boardgame.NewGameManager(memorygame.NewDelegate(), storagememory.NewStorageManager())
	if err != nil {
		t.Fatalf("legal: building memory fixture manager: %v", err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatalf("legal: building memory fixture game: %v", err)
	}
	state, ok := game.CurrentState().(boardgame.State)
	if !ok {
		t.Fatalf("legal: memory fixture CurrentState() was not mutable")
	}
	return game, state
}

// newBlackjackGame builds a fresh blackjack game (Task 5's fixture for
// AllActivePlayers — see the design spec §8's moveStartRoundCleanup acid
// test: blackjack's playerState carries Eliminated/Stood/PlayerInactive).
func newBlackjackGame(t *testing.T) (*boardgame.Game, boardgame.State) {
	t.Helper()
	manager, err := boardgame.NewGameManager(blackjackgame.NewDelegate(), storagememory.NewStorageManager())
	if err != nil {
		t.Fatalf("legal: building blackjack fixture manager: %v", err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatalf("legal: building blackjack fixture game: %v", err)
	}
	state, ok := game.CurrentState().(boardgame.State)
	if !ok {
		t.Fatalf("legal: blackjack fixture CurrentState() was not mutable")
	}
	return game, state
}

func newCheckersGame(t *testing.T) (*boardgame.Game, boardgame.State) {
	t.Helper()
	manager, err := boardgame.NewGameManager(checkers.NewDelegate(), storagememory.NewStorageManager())
	if err != nil {
		t.Fatalf("legal: building checkers fixture manager: %v", err)
	}
	game, err := manager.NewDefaultGame()
	if err != nil {
		t.Fatalf("legal: building checkers fixture game: %v", err)
	}
	state, ok := game.CurrentState().(boardgame.State)
	if !ok {
		t.Fatalf("legal: checkers fixture CurrentState() was not mutable")
	}
	return game, state
}

// memoryMoveWithCardIndex returns a fresh example move from game's manager
// that has a CardIndex int property (memory's RevealCard move), with
// CardIndex set to cardIndex.
func memoryMoveWithCardIndex(t *testing.T, game *boardgame.Game, cardIndex int) boardgame.Move {
	t.Helper()
	for _, mv := range game.Manager().ExampleMoves() {
		if _, ok := mv.Reader().Props()["CardIndex"]; ok {
			if err := mv.ReadSetter().SetIntProp("CardIndex", cardIndex); err != nil {
				t.Fatalf("legal: setting CardIndex: %v", err)
			}
			return mv
		}
	}
	t.Fatal("legal: no memory move with a CardIndex property found")
	return nil
}

// checkersMoveWithTokenIndex returns a fresh example move from game's
// manager that has a TokenIndexToMove enum property (checkers' MoveToken
// move), with TokenIndexToMove set to the given key.
func checkersMoveWithTokenIndex(t *testing.T, game *boardgame.Game, key int) boardgame.Move {
	t.Helper()
	for _, mv := range game.Manager().ExampleMoves() {
		if _, ok := mv.Reader().Props()["TokenIndexToMove"]; ok {
			val, err := mv.ReadSetter().EnumProp("TokenIndexToMove")
			if err != nil {
				t.Fatalf("legal: reading TokenIndexToMove enum prop: %v", err)
			}
			if err := val.SetValue(enum.EnumKey(key)); err != nil {
				t.Fatalf("legal: setting TokenIndexToMove: %v", err)
			}
			return mv
		}
	}
	t.Fatal("legal: no checkers move with a TokenIndexToMove property found")
	return nil
}

func checkersMoveWithIndexes(t *testing.T, game *boardgame.Game, tokenIndex, spaceIndex int) boardgame.Move {
	t.Helper()
	move := checkersMoveWithTokenIndex(t, game, tokenIndex)
	space, err := move.ReadSetter().EnumProp("SpaceIndex")
	if err != nil {
		t.Fatalf("legal: reading SpaceIndex enum prop: %v", err)
	}
	if err := space.SetValue(enum.EnumKey(spaceIndex)); err != nil {
		t.Fatalf("legal: setting SpaceIndex: %v", err)
	}
	return move
}

// firstOccupiedIndex returns the lowest index in stack with a non-nil
// component, or -1 if stack is entirely empty.
func firstOccupiedIndex(stack boardgame.ImmutableStack) int {
	for i := 0; i < stack.Len(); i++ {
		if stack.ImmutableComponentAt(i) != nil {
			return i
		}
	}
	return -1
}

// firstEmptyIndex returns the lowest index in stack with a nil component,
// or -1 if stack is entirely full.
func firstEmptyIndex(stack boardgame.ImmutableStack) int {
	for i := 0; i < stack.Len(); i++ {
		if stack.ImmutableComponentAt(i) == nil {
			return i
		}
	}
	return -1
}

// firstSpaceWithColor returns the lowest checkers Spaces index whose
// occupying token's Color enum property equals wantMatch's-ness against
// currentPlayerColor: if wantMatch is true, the first index whose token
// Color equals currentPlayerColor; if false, the first index whose token
// Color does NOT equal currentPlayerColor. Returns -1 if no such index
// exists. Used by ComponentPropEqualsCurrentPlayer's conformance fixtures
// (checkersOwnToken / checkersOpponentToken).
func firstSpaceWithColor(t *testing.T, spaces boardgame.ImmutableStack, currentPlayerColor enum.ImmutableVal, wantMatch bool) int {
	t.Helper()
	for i := 0; i < spaces.Len(); i++ {
		c := spaces.ImmutableComponentAt(i)
		if c == nil {
			continue
		}
		tokenColor, err := c.Values().Reader().ImmutableEnumProp("Color")
		if err != nil {
			t.Fatalf("legal: reading token Color at Spaces[%d]: %v", i, err)
		}
		if tokenColor.Equals(currentPlayerColor) == wantMatch {
			return i
		}
	}
	return -1
}

func memoryVisiblePair(t *testing.T, wantMatch bool) legalFixture {
	t.Helper()
	game, state := newMemoryGame(t)
	gameRS := state.GameState().ReadSetter()
	hidden, err := gameRS.StackProp("HiddenCards")
	if err != nil {
		t.Fatal("legal: reading HiddenCards:", err)
	}
	visible, err := gameRS.StackProp("VisibleCards")
	if err != nil {
		t.Fatal("legal: reading VisibleCards:", err)
	}
	leftIndex, rightIndex := -1, -1
	for i := 0; i < hidden.Len() && leftIndex < 0; i++ {
		left := hidden.ComponentAt(i)
		if left == nil {
			continue
		}
		leftType, err := left.Values().Reader().StringProp("Type")
		if err != nil {
			t.Fatal("legal: reading left memory Type:", err)
		}
		for j := i + 1; j < hidden.Len(); j++ {
			right := hidden.ComponentAt(j)
			if right == nil {
				continue
			}
			rightType, err := right.Values().Reader().StringProp("Type")
			if err != nil {
				t.Fatal("legal: reading right memory Type:", err)
			}
			if (leftType == rightType) == wantMatch {
				leftIndex, rightIndex = i, j
				break
			}
		}
	}
	if leftIndex < 0 {
		t.Fatalf("legal: no memory pair found (wantMatch=%t)", wantMatch)
	}
	left, right := hidden.ComponentAt(leftIndex), hidden.ComponentAt(rightIndex)
	if err := left.MoveTo(visible, 3); err != nil {
		t.Fatal("legal: moving first memory card:", err)
	}
	if err := right.MoveTo(visible, 7); err != nil {
		t.Fatal("legal: moving second memory card:", err)
	}
	move := memoryMoveWithCardIndex(t, game, 7)
	return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
}

// legalFixtureBuilders is the named-fixture registry the conformance corpus
// JSON files (testdata/conformance/*.json) reference by name, and that
// catalog_test.go's unit tests also draw on directly.
var legalFixtureBuilders = map[string]func(t *testing.T) legalFixture{
	// countsDefault: an untouched fresh countsgame (internal/countsgame).
	// game.Bank holds six cubes of each of the four metals, every player's
	// Purse is empty and holds at most four of a metal, and game.ActiveCard
	// holds the card whose Gain is two iron and one silver. No move.
	"countsDefault": func(t *testing.T) legalFixture {
		game, state := newCountsGame(t)
		return legalFixture{state: state, chest: game.Manager().Chest()}
	},
	// countsBankShortOfIron: countsDefault, but the bank holds only one
	// iron cube, one fewer than the active card's Gain needs.
	"countsBankShortOfIron": func(t *testing.T) legalFixture {
		game, state := newCountsGame(t)
		gameState, players := countsgame.States(state)
		if err := gameState.Bank.MoveCountsTo(players[1].Purse, []int{countsgame.PurseLimit, 0, 0, 0}); err != nil {
			t.Fatalf("legal: draining the bank's iron: %v", err)
		}
		if err := gameState.Bank.SpaceAt(countsgame.MetalIron).First().MoveToFirstSlot(gameState.Vault.SpaceAt(countsgame.MetalIron)); err != nil {
			t.Fatalf("legal: draining the bank's iron: %v", err)
		}
		return legalFixture{state: state, chest: game.Manager().Chest()}
	},
	// countsNoActiveCard: countsDefault, but game.ActiveCard is empty, so a
	// component path into it selects nothing.
	"countsNoActiveCard": func(t *testing.T) legalFixture {
		game, state := newCountsGame(t)
		gameState, _ := countsgame.States(state)
		if err := gameState.ActiveCard.First().MoveToLastSlot(gameState.Deck); err != nil {
			t.Fatalf("legal: emptying ActiveCard: %v", err)
		}
		return legalFixture{state: state, chest: game.Manager().Chest()}
	},
	// memoryDefault: an untouched fresh memory game. HiddenCards[0..19] are
	// all occupied (FinishSetUp distributes every card), VisibleCards is
	// entirely empty, player 0's CardsLeftToReveal is 2 (ResetForTurnStart),
	// game.NumCards is 20. move.CardIndex is 0.
	"memoryDefault": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryZeroCardsLeft: memoryDefault, but the current player's
	// CardsLeftToReveal is forced to 0.
	"memoryZeroCardsLeft": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		rs := state.CurrentPlayer().ReadSetter()
		if err := rs.SetIntProp("CardsLeftToReveal", 0); err != nil {
			t.Fatalf("legal: setting CardsLeftToReveal: %v", err)
		}
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memorySeatFilled: memoryDefault, but the current player's SeatFilled
	// is forced to true. (Deliberately NOT PlayerInactive: setting the
	// CURRENT player's PlayerInactive to true changes who counts as current
	// player — PlayerMayBeActive/EnsureValid skip inactive players — which
	// would make the fixture self-defeating for a player.* path predicate.
	// SeatFilled/SeatClosed (behaviors.Seat) don't feed PlayerMayBeActive,
	// so they're safe for this purpose.)
	"memorySeatFilled": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		rs := state.CurrentPlayer().ReadSetter()
		if err := rs.SetBoolProp("SeatFilled", true); err != nil {
			t.Fatalf("legal: setting SeatFilled: %v", err)
		}
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryVisibleOccupied: memoryDefault, but VisibleCards[0] is occupied
	// by moving a DIFFERENT hidden card (the last one) there directly, so
	// HiddenCards[0] stays occupied too. move.CardIndex is 0.
	"memoryVisibleOccupied": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		gameRS := state.GameState().ReadSetter()
		hidden, err := gameRS.StackProp("HiddenCards")
		if err != nil {
			t.Fatalf("legal: reading HiddenCards: %v", err)
		}
		visible, err := gameRS.StackProp("VisibleCards")
		if err != nil {
			t.Fatalf("legal: reading VisibleCards: %v", err)
		}
		other := hidden.ComponentAt(hidden.Len() - 1)
		if err := other.MoveTo(visible, 0); err != nil {
			t.Fatalf("legal: moving a hidden card into VisibleCards[0]: %v", err)
		}
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	"memoryVisibleMatchingSparse": func(t *testing.T) legalFixture {
		return memoryVisiblePair(t, true)
	},
	"memoryVisibleDifferentSparse": func(t *testing.T) legalFixture {
		return memoryVisiblePair(t, false)
	},
	// memoryNoMove: memoryDefault's state, but with a nil Move — exercises
	// the Unknown-on-missing-move-context path for any predicate whose
	// Reads includes a move.* path.
	"memoryNoMove": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		return legalFixture{state: state, move: nil, chest: game.Manager().Chest()}
	},
	// checkersDefault: an untouched fresh checkers game (SeatPlayer +
	// PlaceToken fixups have already run, so 24 of the 64 Spaces are
	// occupied). move.TokenIndexToMove is set to the first occupied space.
	"checkersDefault": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		gameRS := state.GameState().ReadSetter()
		spaces, err := gameRS.StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		idx := firstOccupiedIndex(spaces)
		if idx < 0 {
			t.Fatal("legal: checkers fixture has no occupied space")
		}
		move := checkersMoveWithTokenIndex(t, game, idx)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// checkersEmptySpace: checkersDefault, but move.TokenIndexToMove is set
	// to the first EMPTY space instead.
	"checkersEmptySpace": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		gameRS := state.GameState().ReadSetter()
		spaces, err := gameRS.StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		idx := firstEmptyIndex(spaces)
		if idx < 0 {
			t.Fatal("legal: checkers fixture has no empty space")
		}
		move := checkersMoveWithTokenIndex(t, game, idx)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// checkersCrownedToken: checkersDefault, but the token at
	// move.TokenIndexToMove has its DYNAMIC Crowned value set to true — for
	// component-path predicates over DynamicComponentValues.
	"checkersCrownedToken": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		spaces, err := state.GameState().ReadSetter().StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		idx := firstOccupiedIndex(spaces)
		if idx < 0 {
			t.Fatal("legal: checkers fixture has no occupied space")
		}
		if err := spaces.ComponentAt(idx).DynamicValues().ReadSetter().SetBoolProp("Crowned", true); err != nil {
			t.Fatalf("legal: crowning token: %v", err)
		}
		move := checkersMoveWithTokenIndex(t, game, idx)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// checkersNoMove: checkersDefault's state, but with a nil Move.
	"checkersNoMove": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		return legalFixture{state: state, move: nil, chest: game.Manager().Chest()}
	},
	// checkersDistinctSpaces supplies two distinct, valid enum-valued move
	// fields for MaySwapComponentsByKey's pass case.
	"checkersDistinctSpaces": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		spaces, err := state.GameState().ReadSetter().StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		first := firstOccupiedIndex(spaces)
		second := firstEmptyIndex(spaces)
		if first < 0 || second < 0 || first == second {
			t.Fatal("legal: checkers fixture does not have two distinct valid spaces")
		}
		move := checkersMoveWithIndexes(t, game, first, second)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// checkersOwnToken: checkersDefault, but move.TokenIndexToMove is set to
	// a space occupied by a token whose Color matches the CURRENT player's
	// Color — for ComponentPropEqualsCurrentPlayer's Pass case.
	"checkersOwnToken": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		gameRS := state.GameState().ReadSetter()
		spaces, err := gameRS.StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		playerColor, err := state.ImmutableCurrentPlayer().Reader().ImmutableEnumProp("Color")
		if err != nil {
			t.Fatalf("legal: reading current player's Color: %v", err)
		}
		idx := firstSpaceWithColor(t, spaces, playerColor, true)
		if idx < 0 {
			t.Fatal("legal: checkers fixture has no space occupied by the current player's own color")
		}
		move := checkersMoveWithTokenIndex(t, game, idx)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// checkersOpponentToken: checkersDefault, but move.TokenIndexToMove is
	// set to a space occupied by a token whose Color does NOT match the
	// CURRENT player's Color — for ComponentPropEqualsCurrentPlayer's Fail
	// case.
	"checkersOpponentToken": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		gameRS := state.GameState().ReadSetter()
		spaces, err := gameRS.StackProp("Spaces")
		if err != nil {
			t.Fatalf("legal: reading Spaces: %v", err)
		}
		playerColor, err := state.ImmutableCurrentPlayer().Reader().ImmutableEnumProp("Color")
		if err != nil {
			t.Fatalf("legal: reading current player's Color: %v", err)
		}
		idx := firstSpaceWithColor(t, spaces, playerColor, false)
		if idx < 0 {
			t.Fatal("legal: checkers fixture has no space occupied by an opposing color")
		}
		move := checkersMoveWithTokenIndex(t, game, idx)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	"checkersBlackFirst": func(t *testing.T) legalFixture {
		game, state := newCheckersGame(t)
		spaces, err := state.GameState().ReadSetter().StackProp("Spaces")
		if err != nil {
			t.Fatal("legal: reading Spaces:", err)
		}
		index := -1
		first := firstOccupiedIndex(spaces)
		for i := 0; i < spaces.Len(); i++ {
			component := spaces.ComponentAt(i)
			if component == nil {
				continue
			}
			color, err := component.Values().Reader().ImmutableEnumProp("Color")
			if err != nil {
				t.Fatal("legal: reading token Color:", err)
			}
			if color.String() == "Black" {
				index = i
				break
			}
		}
		if index < 0 {
			t.Fatal("legal: no black checker token found")
		}
		if index != first {
			if err := spaces.SwapComponents(index, first); err != nil {
				t.Fatal("legal: moving black checker to first occupied slot:", err)
			}
		}
		return legalFixture{state: state, move: checkersMoveWithTokenIndex(t, game, first), chest: game.Manager().Chest()}
	},
	// memoryCardAlreadyRevealed: memoryDefault, but HiddenCards[0] is moved
	// directly to VisibleCards[0] (the mirrored slot), so at idx 0 the
	// hidden stack is empty and the visible stack is occupied — for
	// RevealableCardAt's "already revealed" Fail branch.
	"memoryCardAlreadyRevealed": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		gameRS := state.GameState().ReadSetter()
		hidden, err := gameRS.StackProp("HiddenCards")
		if err != nil {
			t.Fatalf("legal: reading HiddenCards: %v", err)
		}
		visible, err := gameRS.StackProp("VisibleCards")
		if err != nil {
			t.Fatalf("legal: reading VisibleCards: %v", err)
		}
		card := hidden.ComponentAt(0)
		if card == nil {
			t.Fatal("legal: expected HiddenCards[0] to be occupied")
		}
		if err := card.MoveTo(visible, 0); err != nil {
			t.Fatalf("legal: moving HiddenCards[0] to VisibleCards[0]: %v", err)
		}
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryCardNeverThere: memoryDefault, but HiddenCards[0] is moved to a
	// DIFFERENT visible slot (5), so at idx 0 both the hidden and visible
	// stacks are empty — for RevealableCardAt's "no card here" Fail branch.
	"memoryCardNeverThere": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		gameRS := state.GameState().ReadSetter()
		hidden, err := gameRS.StackProp("HiddenCards")
		if err != nil {
			t.Fatalf("legal: reading HiddenCards: %v", err)
		}
		visible, err := gameRS.StackProp("VisibleCards")
		if err != nil {
			t.Fatalf("legal: reading VisibleCards: %v", err)
		}
		card := hidden.ComponentAt(0)
		if card == nil {
			t.Fatal("legal: expected HiddenCards[0] to be occupied")
		}
		if err := card.MoveTo(visible, 5); err != nil {
			t.Fatalf("legal: moving HiddenCards[0] to VisibleCards[5]: %v", err)
		}
		move := memoryMoveWithCardIndex(t, game, 0)
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryTargetPlayerOne: memoryDefault, but move.TargetPlayerIndex is
	// forced to player 1 while the current player stays 0 — for
	// ProposerIsCurrentPlayer's "it's not your turn" Fail branch (target !=
	// current player).
	"memoryTargetPlayerOne": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		move := memoryMoveWithCardIndex(t, game, 0)
		if err := move.ReadSetter().SetPlayerIndexProp("TargetPlayerIndex", boardgame.PlayerIndex(1)); err != nil {
			t.Fatalf("legal: setting TargetPlayerIndex: %v", err)
		}
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryTargetObserver: memoryDefault, but move.TargetPlayerIndex is
	// forced to boardgame.ObserverPlayerIndex — for ProposerIsCurrentPlayer's
	// "target player is not valid" Fail branch (a special negative index
	// that PlayerIndex.Valid() treats as valid, but which is not a
	// legitimate move target).
	"memoryTargetObserver": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		move := memoryMoveWithCardIndex(t, game, 0)
		if err := move.ReadSetter().SetPlayerIndexProp("TargetPlayerIndex", boardgame.ObserverPlayerIndex); err != nil {
			t.Fatalf("legal: setting TargetPlayerIndex: %v", err)
		}
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryTargetOutOfRange: memoryDefault, but move.TargetPlayerIndex is
	// one past the last player -- for ProposerIsPlayerFromMove's
	// out-of-bounds branch (it must not be advanced to some valid player).
	"memoryTargetOutOfRange": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		move := memoryMoveWithCardIndex(t, game, 0)
		outOfRange := boardgame.PlayerIndex(len(state.ImmutablePlayerStates()))
		if err := move.ReadSetter().SetPlayerIndexProp("TargetPlayerIndex", outOfRange); err != nil {
			t.Fatalf("legal: setting TargetPlayerIndex: %v", err)
		}
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// memoryTargetInactive: memoryDefault (move.TargetPlayerIndex is 0), but
	// player 0 is inactive -- ProposerIsPlayerFromMove names exactly the
	// player the field holds, so it is not advanced to the next active one.
	"memoryTargetInactive": func(t *testing.T) legalFixture {
		game, state := newMemoryGame(t)
		move := memoryMoveWithCardIndex(t, game, 0)
		if err := move.ReadSetter().SetPlayerIndexProp("TargetPlayerIndex", 0); err != nil {
			t.Fatalf("legal: setting TargetPlayerIndex: %v", err)
		}
		if err := state.PlayerStates()[0].ReadSetter().SetBoolProp("PlayerInactive", true); err != nil {
			t.Fatalf("legal: setting PlayerInactive: %v", err)
		}
		return legalFixture{state: state, move: move, chest: game.Manager().Chest()}
	},
	// blackjackAllFinished: a fresh blackjack game with every active
	// player's Stood forced to true (so AllActivePlayers(Any(Eliminated,
	// Stood)) Passes for every one of them).
	"blackjackAllFinished": func(t *testing.T) legalFixture {
		game, state := newBlackjackGame(t)
		for _, p := range state.PlayerStates() {
			rs := p.ReadSetter()
			if err := rs.SetBoolProp("Stood", true); err != nil {
				t.Fatalf("legal: setting Stood: %v", err)
			}
		}
		return legalFixture{state: state, move: nil, chest: game.Manager().Chest()}
	},
	// blackjackOneUnfinished: blackjackAllFinished, but player 0's Stood is
	// forced back to false (and Eliminated stays false) — one active player
	// with neither condition true, so AllActivePlayers(Any(Eliminated,
	// Stood)) Fails.
	"blackjackOneUnfinished": func(t *testing.T) legalFixture {
		game, state := newBlackjackGame(t)
		players := state.PlayerStates()
		for i, p := range players {
			rs := p.ReadSetter()
			if i == 0 {
				if err := rs.SetBoolProp("Stood", false); err != nil {
					t.Fatalf("legal: setting Stood: %v", err)
				}
				continue
			}
			if err := rs.SetBoolProp("Stood", true); err != nil {
				t.Fatalf("legal: setting Stood: %v", err)
			}
		}
		return legalFixture{state: state, move: nil, chest: game.Manager().Chest()}
	},
	// blackjackInactiveSkipped: blackjackOneUnfinished's unfinished player
	// (player 0) is additionally marked PlayerInactive, so
	// behaviors.PlayerIsInactive skips it entirely and
	// AllActivePlayers(Any(Eliminated, Stood)) Passes (every ACTIVE player
	// has Stood).
	"blackjackInactiveSkipped": func(t *testing.T) legalFixture {
		game, state := newBlackjackGame(t)
		players := state.PlayerStates()
		for i, p := range players {
			rs := p.ReadSetter()
			if i == 0 {
				if err := rs.SetBoolProp("Stood", false); err != nil {
					t.Fatalf("legal: setting Stood: %v", err)
				}
				if err := rs.SetBoolProp("PlayerInactive", true); err != nil {
					t.Fatalf("legal: setting PlayerInactive: %v", err)
				}
				continue
			}
			if err := rs.SetBoolProp("Stood", true); err != nil {
				t.Fatalf("legal: setting Stood: %v", err)
			}
		}
		return legalFixture{state: state, move: nil, chest: game.Manager().Chest()}
	},
}

// buildLegalFixture looks up name in legalFixtureBuilders and builds it,
// failing the test if name is unregistered.
func buildLegalFixture(t *testing.T, name string) legalFixture {
	t.Helper()
	builder, ok := legalFixtureBuilders[name]
	if !ok {
		t.Fatalf("legal: unknown fixture %q", name)
	}
	return builder(t)
}

// resolveSpecViaRegistry resolves spec against registry directly — a
// minimal stand-in for package boardgame's unexported resolveLegalSpecs,
// which this (external) package cannot call. It's sufficient for this
// package's own predicates, none of which are compositors: it looks spec.Name
// up in registry and invokes that constructor, handing it a resolve closure
// that recurses through the same registry (for forward-compatibility with a
// future constructor that composes sub-specs of its own).
func resolveSpecViaRegistry(spec legal.Spec, registry []*legal.PredicateConstructor, chest *boardgame.ComponentChest) (*legal.Predicate, error) {
	for _, c := range registry {
		if c.Name != spec.Name {
			continue
		}
		resolve := func(sub legal.Spec) (*legal.Predicate, error) {
			return resolveSpecViaRegistry(sub, registry, chest)
		}
		return c.Constructor(spec, chest, resolve)
	}
	return nil, fmt.Errorf("legal: unknown predicate name %q", spec.Name)
}

// resolvePredicateForTest resolves spec against DefaultConstructors(),
// failing the test on error.
func resolvePredicateForTest(t *testing.T, spec legal.Spec) *legal.Predicate {
	t.Helper()
	pred, err := resolveSpecViaRegistry(spec, legal.DefaultConstructors(), nil)
	if err != nil {
		t.Fatalf("legal: resolving spec %+v: %v", spec, err)
	}
	return pred
}

// outcomeString renders an Outcome the way the conformance corpus JSON
// spells verdicts ("pass", "fail", "unknown").
func outcomeString(o legal.Outcome) string {
	switch o {
	case legal.Pass:
		return "pass"
	case legal.Fail:
		return "fail"
	case legal.Unknown:
		return "unknown"
	default:
		return "invalid"
	}
}

// conformanceCase is one row of a conformance corpus file's "cases" array.
type conformanceCase struct {
	Spec     legal.Spec `json:"spec"`
	Fixture  string     `json:"fixture"`
	Proposer int        `json:"proposer"`
	Expect   string     `json:"expect"`
	// Template, if set, pins the Fail template key this case's Verdict must
	// carry (Verdict.Message.Template). Optional — most useful (and, by
	// convention, always populated) on "fail" cases, where it is what
	// actually distinguishes e.g. mayMoveTo's TemplateNoComponentToMove
	// case from its TemplateMayNotMoveTo case; both expect "fail" but for
	// different reasons, and without pinning the template a corpus edit
	// that silently swapped one for the other would go undetected. Empty
	// (the zero value) means "don't check the template" — used for "pass"
	// (Message is nil) and "unknown" (Reason, not Message, carries the
	// explanation) cases, where there is nothing meaningful to pin.
	Template string `json:"template,omitempty"`
}

// conformanceFile is the top-level shape of a
// testdata/conformance/<name>.json file. This format IS the future Go<->TS
// conformance contract (design spec §6/§9) — keep it dumb JSON.
type conformanceFile struct {
	Predicate string            `json:"predicate"`
	Cases     []conformanceCase `json:"cases"`
}

// TestConformanceCorpus loads every file in testdata/conformance/, resolves
// each case's spec through DefaultConstructors(), builds the named fixture,
// and asserts the resulting Verdict's Outcome matches the case's expected
// verdict.
func TestConformanceCorpus(t *testing.T) {
	paths, err := filepath.Glob("testdata/conformance/*.json")
	if err != nil {
		t.Fatalf("legal: globbing conformance corpus: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("legal: no conformance corpus files found under testdata/conformance/")
	}

	for _, path := range paths {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("legal: reading %s: %v", path, err)
			}
			var cf conformanceFile
			if err := json.Unmarshal(data, &cf); err != nil {
				t.Fatalf("legal: parsing %s: %v", path, err)
			}
			if len(cf.Cases) < 3 {
				t.Fatalf("legal: %s has %d cases, want >= 3", path, len(cf.Cases))
			}
			for i, c := range cf.Cases {
				c := c
				t.Run(fmt.Sprintf("case_%d", i), func(t *testing.T) {
					if c.Spec.Name != cf.Predicate {
						t.Fatalf("legal: case spec name %q does not match file predicate %q", c.Spec.Name, cf.Predicate)
					}
					fixture := buildLegalFixture(t, c.Fixture)
					pred := resolvePredicateForTest(t, c.Spec)
					// legal.Evaluate, not pred.Evaluate: the corpus runs every
					// catalog predicate under the engine's read enforcement,
					// so a catalog predicate resolving a path outside its
					// declared Reads (or reading a withheld move) fails here.
					verdict := legal.Evaluate(pred, fixture.context(boardgame.PlayerIndex(c.Proposer)))
					if got := outcomeString(verdict.Outcome); got != c.Expect {
						t.Errorf("legal: %s case %d (%s, fixture %s): got %s, want %s (verdict: %+v)", path, i, c.Spec.Name, c.Fixture, got, c.Expect, verdict)
					}
					if c.Template != "" {
						if verdict.Message == nil || verdict.Message.Template != c.Template {
							t.Errorf("legal: %s case %d (%s, fixture %s): template = %+v, want %q", path, i, c.Spec.Name, c.Fixture, verdict.Message, c.Template)
						}
					}
				})
			}
		})
	}
}
