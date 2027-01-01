package countsgame

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/storage/memory"
)

func newTestGame(t *testing.T) *boardgame.Game {
	t.Helper()
	manager, err := boardgame.NewGameManager(NewDelegate(), memory.NewStorageManager())
	if err != nil {
		t.Fatalf("NewGameManager: %v", err)
	}
	manager.Internals().UseManualTimers()
	t.Cleanup(manager.Internals().Close)
	game, err := manager.NewGame(2, nil, nil)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	return game
}

// scratch returns a mutable copy of the game's state to arrange positions in.
func scratch(t *testing.T, game *boardgame.Game) (*gameState, []*playerState) {
	t.Helper()
	copied, err := game.CurrentState().Copy(false)
	if err != nil {
		t.Fatal(err)
	}
	return States(copied)
}

func wantCounts(t *testing.T, name string, board boardgame.ImmutableBoard, want ...int) {
	t.Helper()
	if got := board.Counts(); !reflect.DeepEqual(got, want) {
		t.Errorf("%s holds %v; want %v", name, got, want)
	}
}

// wantSpaceError checks that err blames the named space.
func wantSpaceError(t *testing.T, err error, space string, index int) {
	t.Helper()
	var spaceErr *boardgame.BoardSpaceError
	if !errors.As(err, &spaceErr) {
		t.Fatalf("error %v is not a BoardSpaceError", err)
	}
	if spaceErr.Space != space || spaceErr.Index != index || !strings.HasPrefix(err.Error(), space+": ") {
		t.Errorf("error %q blames space %q (%d); want %q (%d)", err, spaceErr.Space, spaceErr.Index, space, index)
	}
}

func TestCountsFollowSpaceOrder(t *testing.T) {
	game, players := scratch(t, newTestGame(t))
	wantCounts(t, "bank", game.Bank, CubesPerMetal, CubesPerMetal, CubesPerMetal, CubesPerMetal)
	wantCounts(t, "purse", players[0].Purse, 0, 0, 0, 0)

	counts := game.Bank.Counts()
	counts[0] = 99
	wantCounts(t, "bank after its Counts result was edited", game.Bank, CubesPerMetal, CubesPerMetal, CubesPerMetal, CubesPerMetal)
}

func TestMoveCountsToMovesEverySpace(t *testing.T) {
	game, players := scratch(t, newTestGame(t))
	purse := players[0].Purse

	first := game.Bank.SpaceAt(MetalSilver).ComponentAt(0).ID()
	if err := game.Bank.MoveCountsTo(purse, []int{2, 0, 1, 4}); err != nil {
		t.Fatal(err)
	}
	wantCounts(t, "bank", game.Bank, 4, 6, 5, 2)
	wantCounts(t, "purse", purse, 2, 0, 1, 4)
	if got := purse.SpaceAt(MetalSilver).ComponentAt(0).ID(); got != first {
		t.Error("the first component of the source space is not the one that moved")
	}

	// A vector of zeros is allowed and moves nothing.
	if err := game.Bank.MoveCountsTo(purse, []int{0, 0, 0, 0}); err != nil {
		t.Errorf("a vector of zeros was refused: %v", err)
	}
	wantCounts(t, "purse", purse, 2, 0, 1, 4)
}

// If any one space cannot supply or accept its count, nothing moves at all,
// MayMoveCountsTo said so beforehand, and the error names the space.
func TestMoveCountsToIsAllOrNothing(t *testing.T) {
	game, players := scratch(t, newTestGame(t))
	purse := players[0].Purse

	// The destination space is too small: a purse holds PurseLimit of a metal.
	tooMany := []int{2, 1, PurseLimit + 1, 0}
	may := game.Bank.MayMoveCountsTo(purse, tooMany)
	err := game.Bank.MoveCountsTo(purse, tooMany)
	if may == nil || err == nil || may.Error() != err.Error() {
		t.Fatalf("MayMoveCountsTo said %v, MoveCountsTo said %v", may, err)
	}
	wantSpaceError(t, err, "Silver", MetalSilver)
	wantCounts(t, "bank", game.Bank, 6, 6, 6, 6)
	wantCounts(t, "purse", purse, 0, 0, 0, 0)

	// The source space is short, in the last space checked.
	if err := game.Bank.MoveCountsTo(purse, []int{1, 1, 1, 0}); err != nil {
		t.Fatal(err)
	}
	err = purse.MoveCountsTo(game.Bank, []int{1, 1, 1, 1})
	wantSpaceError(t, err, "Gold", MetalGold)
	wantCounts(t, "purse", purse, 1, 1, 1, 0)
	wantCounts(t, "bank", game.Bank, 5, 5, 5, 6)
}

func TestMoveCountsToRefusesMismatchedShapes(t *testing.T) {
	game, players := scratch(t, newTestGame(t))
	purse := players[0].Purse
	cubes := game.Bank.SpaceAt(0).Deck()

	for name, test := range map[string]struct {
		dest   boardgame.Board
		counts []int
		want   string
	}{
		"too few counts":      {purse, []int{1, 1, 1}, "counts has 3 entries but the boards have 4 spaces"},
		"too many counts":     {purse, []int{1, 1, 1, 1, 1}, "counts has 5 entries"},
		"no counts":           {purse, nil, "counts has 0 entries"},
		"a negative count":    {purse, []int{1, -1, 0, 0}, "Bronze: component count must be non-negative"},
		"the same board":      {game.Bank, []int{0, 0, 0, 0}, "the same board"},
		"a positional board":  {cubes.NewBoard(4, 0), []int{0, 0, 0, 0}, "not keyed by the same enum"},
		"another player's ok": {players[1].Purse, []int{0, 0, 0, 0}, ""},
	} {
		may := game.Bank.MayMoveCountsTo(test.dest, test.counts)
		err := game.Bank.MoveCountsTo(test.dest, test.counts)
		if test.want == "" {
			if may != nil || err != nil {
				t.Errorf("%s: refused with %v / %v", name, may, err)
			}
			continue
		}
		if may == nil || err == nil || !strings.Contains(err.Error(), test.want) || may.Error() != err.Error() {
			t.Errorf("%s: MayMoveCountsTo said %v, MoveCountsTo said %v; want %q", name, may, err, test.want)
		}
	}
	wantCounts(t, "bank", game.Bank, 6, 6, 6, 6)
}

// Stack constraints on the destination are checked against the transfer as a
// whole, and a refusal in a later space leaves the earlier spaces untouched.
func TestMoveCountsToHonorsDestinationConstraints(t *testing.T) {
	game, _ := scratch(t, newTestGame(t))

	if err := game.Bank.MoveCountsTo(game.Vault, []int{2, 2, 0, 1}); err != nil {
		t.Fatalf("a transfer the constraints allow was refused: %v", err)
	}
	wantCounts(t, "vault", game.Vault, 2, 2, 0, 1)

	// Put an iron cube at the front of the bank's silver pile. The vault's
	// silver pile takes cubes of one metal only, so moving two from that
	// pile is refused -- and the iron pile's part must not happen either.
	if err := game.Bank.SpaceAt(MetalIron).First().MoveToFirstSlot(game.Bank.SpaceAt(MetalSilver)); err != nil {
		t.Fatal(err)
	}
	mixed := []int{1, 0, 2, 0}
	may := game.Bank.MayMoveCountsTo(game.Vault, mixed)
	err := game.Bank.MoveCountsTo(game.Vault, mixed)
	if may == nil || err == nil {
		t.Fatalf("a transfer mixing metals in one vault pile was allowed: %v / %v", may, err)
	}
	wantSpaceError(t, err, "Silver", MetalSilver)
	wantCounts(t, "vault", game.Vault, 2, 2, 0, 1)
	wantCounts(t, "bank", game.Bank, 3, 4, 7, 5)
}

// A constraint on one pile sees what the transfer already gave the other
// piles: a cap on the whole pool refuses a vector that exceeds it only in
// total, even though no pile alone receives more than one.
func TestMoveCountsToChecksConstraintsAcrossSpaces(t *testing.T) {
	game, _ := scratch(t, newTestGame(t))

	overLimit := []int{1, 1, 1, 1}
	may := game.Bank.MayMoveCountsTo(game.Crate, overLimit)
	err := game.Bank.MoveCountsTo(game.Crate, overLimit)
	if may == nil || err == nil {
		t.Fatalf("four cubes went into a crate that holds %d: %v / %v", CrateLimit, may, err)
	}
	wantSpaceError(t, err, "Gold", MetalGold)
	wantCounts(t, "crate", game.Crate, 0, 0, 0, 0)
	wantCounts(t, "bank", game.Bank, 6, 6, 6, 6)

	if err := game.Bank.MoveCountsTo(game.Crate, []int{1, 0, 1, 1}); err != nil {
		t.Fatalf("a transfer that fills the crate exactly was refused: %v", err)
	}
	wantCounts(t, "crate", game.Crate, 1, 0, 1, 1)
	// A single further cube takes the path that checks without a copy.
	wantSpaceError(t, game.Bank.MoveCountsTo(game.Crate, []int{0, 1, 0, 0}), "Bronze", MetalBronze)
}

// A problem with the boards as a whole is not blamed on a space.
func TestMoveCountsToBetweenStatesBlamesNoSpace(t *testing.T) {
	g := newTestGame(t)
	game, _ := scratch(t, g)
	_, otherPlayers := scratch(t, g)
	err := game.Bank.MoveCountsTo(otherPlayers[0].Purse, []int{1, 0, 0, 0})
	var spaceErr *boardgame.BoardSpaceError
	if err == nil || !strings.Contains(err.Error(), "different states") || errors.As(err, &spaceErr) {
		t.Errorf("a transfer between two states gave error %v; want one about the states, blaming no space", err)
	}
}

// Taking a card's gain is legal exactly when the bank can supply it and the
// purse can hold it: the one declarative relation, with no code of its own.
func TestTakeGainIsLegalWhenTheVectorCanMove(t *testing.T) {
	game := newTestGame(t)
	take := game.MoveByName("Take Gain")

	// Not the current player.
	if err := <-game.ProposeMove(take, 1); err == nil {
		t.Error("the other player took the gain")
	}

	// The first card gains two iron and a silver. A purse holds four of a
	// metal, so it can be taken twice and not a third time.
	for i := 0; i < 2; i++ {
		if err := <-game.ProposeMove(take, 0); err != nil {
			t.Fatalf("take %d: %v", i, err)
		}
	}
	bank, players := States(game.CurrentState())
	wantCounts(t, "purse", players[0].Purse, 4, 0, 2, 0)
	wantCounts(t, "bank", bank.Bank, 2, 6, 4, 6)

	err := <-game.ProposeMove(take, 0)
	if err == nil || !strings.Contains(err.Error(), "Iron") {
		t.Errorf("a third take gave error %v; want one naming Iron", err)
	}
	bank, players = States(game.CurrentState())
	wantCounts(t, "purse after the refusal", players[0].Purse, 4, 0, 2, 0)
	wantCounts(t, "bank after the refusal", bank.Bank, 2, 6, 4, 6)
}

// Payment substitutes gold for what the matching pile cannot cover; whether
// the player can afford the card is just whether that vector can move.
func TestBuyCardPaysTheComputedVector(t *testing.T) {
	game, players := scratch(t, newTestGame(t))
	player := players[0]
	card := Cards[0] // costs one iron and two bronze

	if err := game.Bank.MoveCountsTo(player.Purse, []int{2, 1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	payment := player.Payment(card)
	if want := []int{1, 1, 0, 1}; !reflect.DeepEqual(payment, want) {
		t.Fatalf("payment is %v; want %v", payment, want)
	}
	// One gold short.
	wantSpaceError(t, player.Purse.MayMoveCountsTo(game.Bank, payment), "Gold", MetalGold)

	if err := game.Bank.MoveCountsTo(player.Purse, []int{0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	if err := player.Purse.MoveCountsTo(game.Bank, player.Payment(card)); err != nil {
		t.Fatalf("paying with enough gold: %v", err)
	}
	wantCounts(t, "purse", player.Purse, 1, 0, 0, 0)
	wantCounts(t, "bank", game.Bank, 5, 6, 6, 6)
}

func TestBuyCardMoveChecksAndPaysTheSameVector(t *testing.T) {
	game := newTestGame(t)
	buy := game.MoveByName("Buy Card")

	err := <-game.ProposeMove(buy, 0)
	if err == nil || !strings.Contains(err.Error(), "Gold") {
		t.Fatalf("buying with an empty purse gave error %v; want one naming Gold", err)
	}

	// Two takes give four iron and two silver: still no bronze or gold.
	take := game.MoveByName("Take Gain")
	for i := 0; i < 2; i++ {
		if err := <-game.ProposeMove(take, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-game.ProposeMove(buy, 0); err == nil {
		t.Fatal("bought a card without the bronze or gold to pay for it")
	}
	_, players := States(game.CurrentState())
	wantCounts(t, "purse after the refusals", players[0].Purse, 4, 0, 2, 0)
	if players[0].Bought.NumComponents() != 0 {
		t.Error("a refused purchase took the card")
	}
}

// A card whose vector does not have one entry per metal stops the game from
// booting, rather than failing when the card is first played.
func TestCardVectorOfTheWrongLengthIsABootError(t *testing.T) {
	cards := []*CardValues{
		Cards[0],
		{Gain: []int{1, 0, 0}, Cost: Cards[1].Cost},
	}
	_, err := boardgame.NewGameManager(NewDelegateWithCards(cards), memory.NewStorageManager())
	if err == nil {
		t.Fatal("a card with a three-entry Gain booted")
	}
	for _, want := range []string{"Component 1", "Gain has 3 entries", "Metal", "4 values"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("boot error %q does not mention %q", err, want)
		}
	}
}
