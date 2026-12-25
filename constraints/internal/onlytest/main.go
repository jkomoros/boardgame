/*
Package onlytest is a minimal game used only by the constraints package's
tests. Its states carry only(...) struct tags, so that creating a game manager
for it exercises the tag parser, the constraint constructor's boot-time
validation, and the inflated stacks, end to end.
*/
package onlytest

import (
	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/base"
	"github.com/jkomoros/boardgame/enum"
	"github.com/jkomoros/boardgame/moves"
)

//go:generate boardgame-util codegen

// Keys of the "metal" enum, the Type of a cube.
const (
	MetalIron enum.EnumKey = iota
	MetalGold
)

// Keys of the "rank" enum, the Type of a medal. It shares the member name
// "Gold" with metal, under a different key.
const (
	RankBronze enum.EnumKey = iota
	RankSilver
	RankGold
)

var enums = enum.NewSet()

var metalEnum = enums.MustAdd("metal", map[enum.EnumKey]string{
	MetalIron: "Iron",
	MetalGold: "Gold",
})

var rankEnum = enums.MustAdd("rank", map[enum.EnumKey]string{
	RankBronze: "Bronze",
	RankSilver: "Silver",
	RankGold:   "Gold",
})

// Deck names.
const (
	CubesDeck  = "cubes"
	MedalsDeck = "medals"
	LabelsDeck = "labels"
	BlanksDeck = "blanks"
)

//boardgame:codegen reader
type cube struct {
	base.ComponentValues
	Type   enum.Val
	Weight int
}

// A medal's Type is an enum too, but a different one from a cube's.
//
//boardgame:codegen reader
type medal struct {
	base.ComponentValues
	Type  enum.Val
	Grade enum.Val
}

// A label's Grade is a string where a medal's is an enum, and its Weight is a
// string where a cube's is an int.
//
//boardgame:codegen reader
type label struct {
	base.ComponentValues
	Grade  string
	Weight string
}

// A blank has neither property.
//
//boardgame:codegen reader
type blank struct {
	base.ComponentValues
	Note string
}

// Variant selects which tagged game state, and which decks, a delegate uses.
type Variant int

const (
	// VariantValid has the cubes and blanks decks, and well-formed only()
	// tags.
	VariantValid Variant = iota
	// VariantArgCount is VariantValid with a one-argument only() tag.
	VariantArgCount
	// VariantNonMember is VariantValid with an only() tag whose value is not
	// in the enum.
	VariantNonMember
	// VariantBadProp is VariantValid with an only() tag naming a property no
	// deck has.
	VariantBadProp
	// VariantAllDecks has all four decks and no only() tags; its chest is
	// for exercising OnlyConstructor directly.
	VariantAllDecks
	// VariantAmbiguous is VariantAllDecks with an only() tag whose value
	// means different members on the cubes and medals decks.
	VariantAmbiguous
)

//boardgame:codegen
type gameState struct {
	base.SubState
	Supply   boardgame.Stack `stack:"cubes"`
	Blanks   boardgame.Stack `stack:"blanks"`
	IronBowl boardgame.Stack `stack:"cubes,only(Type,iron)"`
	GoldBowl boardgame.Stack `stack:"cubes,only(component.Type,GOLD)"`
	Heavy    boardgame.Stack `stack:"cubes,only(Weight,3)"`
}

//boardgame:codegen
type argCountGameState struct {
	base.SubState
	Supply   boardgame.Stack `stack:"cubes"`
	Blanks   boardgame.Stack `stack:"blanks"`
	IronBowl boardgame.Stack `stack:"cubes,only(Type)"`
}

//boardgame:codegen
type nonMemberGameState struct {
	base.SubState
	Supply   boardgame.Stack `stack:"cubes"`
	Blanks   boardgame.Stack `stack:"blanks"`
	IronBowl boardgame.Stack `stack:"cubes,only(Type,copper)"`
}

//boardgame:codegen
type badPropGameState struct {
	base.SubState
	Supply   boardgame.Stack `stack:"cubes"`
	Blanks   boardgame.Stack `stack:"blanks"`
	IronBowl boardgame.Stack `stack:"cubes,only(Tpye,iron)"`
}

//boardgame:codegen
type allDecksGameState struct {
	base.SubState
	Supply boardgame.Stack `stack:"cubes"`
	Blanks boardgame.Stack `stack:"blanks"`
	Medals boardgame.Stack `stack:"medals"`
	Labels boardgame.Stack `stack:"labels"`
}

//boardgame:codegen
type ambiguousGameState struct {
	base.SubState
	Supply   boardgame.Stack `stack:"cubes"`
	Blanks   boardgame.Stack `stack:"blanks"`
	Medals   boardgame.Stack `stack:"medals"`
	Labels   boardgame.Stack `stack:"labels"`
	GoldBowl boardgame.Stack `stack:"cubes,only(Type,1)"`
}

//boardgame:codegen
type playerState struct {
	base.SubState
}

type gameDelegate struct {
	base.GameDelegate
	variant Variant
}

// NewDelegate returns a delegate for the given variant.
func NewDelegate(variant Variant) boardgame.GameDelegate {
	return &gameDelegate{variant: variant}
}

func (g *gameDelegate) Name() string {
	return "onlytest"
}

func (g *gameDelegate) ConfigureEnums() *enum.Set {
	return enums
}

// movePass is a player move that does nothing; a game needs at least one
// move to be valid.
//
//boardgame:codegen
type movePass struct {
	moves.Default
}

func (m *movePass) Apply(state boardgame.State) error {
	return nil
}

func (g *gameDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := moves.NewAutoConfigurer(g)
	return moves.Add(
		auto.MustConfig(new(movePass)),
	)
}

func (g *gameDelegate) GameStateConstructor() boardgame.ConfigurableSubState {
	switch g.variant {
	case VariantArgCount:
		return new(argCountGameState)
	case VariantNonMember:
		return new(nonMemberGameState)
	case VariantBadProp:
		return new(badPropGameState)
	case VariantAllDecks:
		return new(allDecksGameState)
	case VariantAmbiguous:
		return new(ambiguousGameState)
	}
	return new(gameState)
}

func (g *gameDelegate) PlayerStateConstructor(index boardgame.PlayerIndex) boardgame.ConfigurableSubState {
	return new(playerState)
}

func (g *gameDelegate) DistributeComponentToStarterStack(state boardgame.ImmutableState, c boardgame.Component) (boardgame.ImmutableStack, error) {
	name := "Supply"
	switch c.Deck().Name() {
	case BlanksDeck:
		name = "Blanks"
	case MedalsDeck:
		name = "Medals"
	case LabelsDeck:
		name = "Labels"
	}
	return state.ImmutableGameState().Reader().ImmutableStackProp(name)
}

func (g *gameDelegate) ConfigureDecks() map[string]*boardgame.Deck {
	cubes := boardgame.NewDeck()
	for _, c := range []struct {
		metal  enum.EnumKey
		weight int
	}{{MetalIron, 3}, {MetalIron, 5}, {MetalGold, 3}, {MetalGold, 5}} {
		cubes.AddComponent(&cube{Type: metalEnum.MustNewVal(c.metal), Weight: c.weight})
	}

	blanks := boardgame.NewDeck()
	blanks.AddComponent(&blank{Note: "blank"})

	decks := map[string]*boardgame.Deck{
		CubesDeck:  cubes,
		BlanksDeck: blanks,
	}

	switch g.variant {
	case VariantAllDecks, VariantAmbiguous:
		medals := boardgame.NewDeck()
		medals.AddComponent(&medal{Type: rankEnum.MustNewVal(RankGold), Grade: rankEnum.MustNewVal(RankSilver)})
		decks[MedalsDeck] = medals

		labels := boardgame.NewDeck()
		labels.AddComponent(&label{Grade: "silver", Weight: "3"})
		decks[LabelsDeck] = labels
	}
	return decks
}
