/*
Package countsgame is a small game used by the framework's own tests of
counted moves between enum-keyed boards (Board.MoveCountsTo and
legal.MayMoveCountsTo). It is not a game anyone plays: it holds the two
shapes real games need and nothing else.

A bank and each player's purse are boards keyed by the same metal enum. A
card carries two count vectors. Taking a card's Gain is the static shape: the
vector is read straight off the card, so its legality is one declarative
relation. Buying a card is the computed shape: gold stands in for any metal
the player is short of, so the game computes the payment vector in ordinary
Go, and both Legal and Apply hand that same vector to the board.
*/
package countsgame

import (
	"errors"
	"strconv"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/base"
	"github.com/jkomoros/boardgame/behaviors"
	"github.com/jkomoros/boardgame/constraints"
	"github.com/jkomoros/boardgame/enum"
	"github.com/jkomoros/boardgame/legal"
	"github.com/jkomoros/boardgame/moves"
)

//go:generate boardgame-util codegen

const (
	cubesDeckName = "cubes"
	cardsDeckName = "cards"

	// CubesPerMetal is how many cubes of each metal start in the bank.
	CubesPerMetal = 6
	// PurseLimit is the most cubes of one metal a purse holds.
	PurseLimit = 4
	// CrateLimit is the most cubes the crate holds, of all metals together.
	CrateLimit = 3
)

// The metals, with gold last: gold pays for any other metal.
//
//boardgame:codegen
const (
	MetalIron = iota
	MetalBronze
	MetalSilver
	MetalGold
)

//boardgame:codegen
type cubeValues struct {
	base.ComponentValues
	Metal int
}

// CardValues is one card. Gain is what taking it moves from the bank to the
// player; Cost is what buying it asks for, before gold is substituted.
//
//boardgame:codegen
type CardValues struct {
	base.ComponentValues
	Gain []int `enum:"Metal"`
	Cost []int `enum:"Metal"`
}

// Cards is the card table, in deck order.
var Cards = []*CardValues{
	{
		Gain: enum.MustCounts(MetalEnum, map[enum.EnumKey]int{MetalIron: 2, MetalSilver: 1}),
		Cost: enum.MustCounts(MetalEnum, map[enum.EnumKey]int{MetalIron: 1, MetalBronze: 2}),
	},
	{
		Gain: enum.MustCounts(MetalEnum, map[enum.EnumKey]int{MetalBronze: 3, MetalGold: 1}),
		Cost: enum.MustCounts(MetalEnum, map[enum.EnumKey]int{MetalSilver: 2}),
	},
}

//boardgame:codegen
type gameState struct {
	base.SubState
	behaviors.CurrentPlayerBehavior
	// Bank is the shared supply: one pile per metal.
	Bank boardgame.Board `stack:"cubes" board:"4" enum:"Metal"`
	// Vault only accepts a cube into the pile of its own metal.
	Vault boardgame.Board `stack:"cubes,0,same(Metal)" board:"4" enum:"Metal"`
	// Crate holds at most CrateLimit cubes across all of its piles.
	Crate      boardgame.Board `stack:"cubes,0,poolmax(CRATE_LIMIT)" board:"4" enum:"Metal"`
	Deck       boardgame.Stack `stack:"cards"`
	ActiveCard boardgame.Stack `stack:"cards,1"`
}

//boardgame:codegen
type playerState struct {
	base.SubState
	Purse  boardgame.Board `stack:"cubes,PURSE_LIMIT" board:"4" enum:"Metal"`
	Bought boardgame.Stack `stack:"cards"`
}

// States returns the concrete game and player states of state.
func States(state boardgame.ImmutableState) (*gameState, []*playerState) {
	game := state.ImmutableGameState().(*gameState)
	players := make([]*playerState, len(state.ImmutablePlayerStates()))
	for index, player := range state.ImmutablePlayerStates() {
		players[index] = player.(*playerState)
	}
	return game, players
}

// Payment is what the player hands over to buy card: each metal the card
// costs from the matching pile as far as it goes, and gold for the rest. It
// does not ask whether the player has that much gold; moving the vector does.
func (p *playerState) Payment(card *CardValues) []int {
	have := p.Purse.Counts()
	payment := make([]int, len(have))
	gold := len(have) - 1
	for metal, owed := range card.Cost {
		matching := min(owed, have[metal])
		payment[metal] += matching
		payment[gold] += owed - matching
	}
	return payment
}

var activeCard = legal.FirstOccupied("game.ActiveCard")

// moveTakeGain moves the active card's Gain from the bank to the current
// player. Its legality is entirely the one relation below.
//
//boardgame:codegen
type moveTakeGain struct{ moves.CurrentPlayer }

func (m *moveTakeGain) Apply(state boardgame.State) error {
	game := state.GameState().(*gameState)
	player := state.CurrentPlayer().(*playerState)
	card := game.ActiveCard.First().Values().(*CardValues)
	return game.Bank.MoveCountsTo(player.Purse, card.Gain)
}

// moveBuyCard pays for the active card and takes it. The payment depends on
// what the player holds, so legality is custom code; it asks the board the
// same question Apply then acts on.
//
//boardgame:codegen
type moveBuyCard struct{ moves.CurrentPlayer }

func (m *moveBuyCard) LegalCustom(state boardgame.ImmutableState, proposer boardgame.PlayerIndex) error {
	game, players := States(state)
	card := game.ActiveCard.ImmutableFirst()
	if card == nil {
		return errors.New("there is no card to buy")
	}
	player := players[game.CurrentPlayer]
	return player.Purse.MayMoveCountsTo(game.Bank, player.Payment(card.Values().(*CardValues)))
}

func (m *moveBuyCard) Apply(state boardgame.State) error {
	game := state.GameState().(*gameState)
	player := state.CurrentPlayer().(*playerState)
	card := game.ActiveCard.First()
	if err := player.Purse.MoveCountsTo(game.Bank, player.Payment(card.Values().(*CardValues))); err != nil {
		return err
	}
	return card.MoveToLastSlot(player.Bought)
}

type gameDelegate struct {
	base.GameDelegate
	cards []*CardValues
}

func (g *gameDelegate) Name() string           { return "countsgame" }
func (g *gameDelegate) MinNumPlayers() int     { return 2 }
func (g *gameDelegate) MaxNumPlayers() int     { return 2 }
func (g *gameDelegate) DefaultNumPlayers() int { return 2 }

func (g *gameDelegate) GameStateConstructor() boardgame.ConfigurableSubState { return new(gameState) }
func (g *gameDelegate) PlayerStateConstructor(boardgame.PlayerIndex) boardgame.ConfigurableSubState {
	return new(playerState)
}

func (g *gameDelegate) ConfigureConstants() boardgame.PropertyCollection {
	return boardgame.PropertyCollection{"PURSE_LIMIT": PurseLimit, "CRATE_LIMIT": CrateLimit}
}

// poolMax is the constraint poolmax(N): the board the destination pile
// belongs to holds at most N components across all of its piles. It is a cap
// no single pile can check alone, so it only works because a counted transfer
// is validated as a whole.
var poolMax = &boardgame.StackConstraintConstructor{
	Name: "poolmax",
	Constructor: func(args []string, chest *boardgame.ComponentChest) (boardgame.StackConstraint, error) {
		if len(args) != 1 {
			return nil, errors.New("poolmax takes one argument")
		}
		limit, err := strconv.Atoi(args[0])
		if err != nil {
			constant, ok := chest.Constant(args[0]).(int)
			if !ok {
				return nil, errors.New("poolmax: " + args[0] + " is not a number or an int constant")
			}
			limit = constant
		}
		return func(destination boardgame.ImmutableStack, proposed []boardgame.ImmutableComponentInstance, state boardgame.ImmutableState) error {
			total := len(proposed)
			for _, count := range destination.ImmutableBoard().Counts() {
				total += count
			}
			if total > limit {
				return errors.New("the pool holds at most " + strconv.Itoa(limit))
			}
			return nil
		}, nil
	},
}

func (g *gameDelegate) ConfigureStackConstraintConstructors() []*boardgame.StackConstraintConstructor {
	return constraints.ExtendDefaults(poolMax)
}

func (g *gameDelegate) ConfigureDecks() map[string]*boardgame.Deck {
	cubes := boardgame.NewDeck()
	for _, metal := range MetalEnum.Values() {
		for i := 0; i < CubesPerMetal; i++ {
			cubes.AddComponent(&cubeValues{Metal: int(metal)})
		}
	}
	cards := boardgame.NewDeck()
	for _, card := range g.cards {
		cards.AddComponent(card)
	}
	return map[string]*boardgame.Deck{cubesDeckName: cubes, cardsDeckName: cards}
}

func (g *gameDelegate) DistributeComponentToStarterStack(state boardgame.ImmutableState, component boardgame.Component) (boardgame.ImmutableStack, error) {
	game, _ := States(state)
	if component.Deck().Name() == cubesDeckName {
		return game.Bank.ImmutableSpaceAtKey(enum.EnumKey(component.Values().(*cubeValues).Metal)), nil
	}
	return game.Deck, nil
}

func (g *gameDelegate) FinishSetUp(state boardgame.State) error {
	game := state.GameState().(*gameState)
	game.CurrentPlayer = 0
	return game.Deck.First().MoveToFirstSlot(game.ActiveCard)
}

func (g *gameDelegate) ConfigureMoves() []boardgame.MoveConfig {
	auto := moves.NewAutoConfigurer(g)
	return moves.Add(
		auto.MustConfig(new(moveTakeGain),
			moves.WithMoveName("Take Gain"),
			moves.WithLegalPreconditions(
				legal.MayMoveCountsTo("game.Bank", "player.Purse", activeCard.Prop("Gain")),
			),
		),
		auto.MustConfig(new(moveBuyCard), moves.WithMoveName("Buy Card")),
	)
}

// NewDelegate returns the game's delegate.
func NewDelegate() boardgame.GameDelegate { return NewDelegateWithCards(Cards) }

// NewDelegateWithCards returns a delegate whose card deck is cards, for tests
// of how a malformed card is reported.
func NewDelegateWithCards(cards []*CardValues) boardgame.GameDelegate {
	return &gameDelegate{cards: cards}
}
