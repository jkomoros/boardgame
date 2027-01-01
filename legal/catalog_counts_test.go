package legal_test

import (
	"strings"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/internal/countsgame"
	"github.com/jkomoros/boardgame/legal"
)

func TestMayMoveCountsTo(t *testing.T) {
	gain := legal.FirstOccupied("game.ActiveCard").Prop("Gain")
	spec := legal.MayMoveCountsTo("game.Bank", "player.Purse", gain)
	if spec.Name != "mayMoveCountsTo" {
		t.Fatalf("Name = %q, want mayMoveCountsTo", spec.Name)
	}
	pred := resolvePredicateForTest(t, spec)
	if pred.ClientEvaluable {
		t.Error("MayMoveCountsTo unexpectedly marked client-evaluable")
	}
	if len(pred.Reads) != 3 {
		t.Fatalf("Reads = %+v, want source, destination, and counts", pred.Reads)
	}
	for path, want := range map[legal.PropPath]boardgame.PropertyType{
		"game.Bank":          boardgame.TypeBoard,
		"player.Purse":       boardgame.TypeBoard,
		legal.PropPath(gain): boardgame.TypeIntSlice,
	} {
		if got := pred.RequiredReadTypes[path]; got != want {
			t.Errorf("required type of %q = %v, want %v", path, got, want)
		}
	}

	// A pass changes nothing.
	fixture := buildLegalFixture(t, "countsDefault")
	game, players := countsgame.States(fixture.state)
	if v := pred.Evaluate(fixture.context(0)); v.Outcome != legal.Pass {
		t.Fatalf("fresh game: verdict = %+v, want Pass", v)
	}
	if got := game.Bank.Counts(); got[0] != countsgame.CubesPerMetal || players[0].Purse.Counts()[0] != 0 {
		t.Fatalf("the predicate moved components: bank %v", got)
	}

	// A failure names the space that is short, in both bindings.
	short := buildLegalFixture(t, "countsBankShortOfIron")
	v := pred.Evaluate(short.context(0))
	if v.Outcome != legal.Fail || v.Message == nil || v.Message.Template != legal.TemplateMayNotMoveCountsTo {
		t.Fatalf("bank short of iron: verdict = %+v, want a %q failure", v, legal.TemplateMayNotMoveCountsTo)
	}
	if space := v.Message.Bindings["space"].S; space == nil || *space != "Iron" {
		t.Errorf("space binding = %v, want Iron", space)
	}
	if detail := v.Message.Bindings["detail"].S; detail == nil || !strings.HasPrefix(*detail, "Iron: ") {
		t.Errorf("detail binding = %v, want it to begin with the space", detail)
	}

	// A failure that is not about one space still binds space, as empty.
	sameBoard := resolvePredicateForTest(t, legal.MayMoveCountsTo("game.Bank", "game.Bank", gain))
	v = sameBoard.Evaluate(fixture.context(0))
	if v.Outcome != legal.Fail || v.Message == nil {
		t.Fatalf("same board: verdict = %+v, want Fail", v)
	}
	if space, ok := v.Message.Bindings["space"]; !ok || space.S == nil || *space.S != "" {
		t.Errorf("same board: space binding = %+v, want present and empty", space)
	}

	// A WithMessage override retargets the failure.
	custom := resolvePredicateForTest(t, spec.WithMessage("game.cannot_gain"))
	if v := custom.Evaluate(short.context(0)); v.Message == nil || v.Message.Template != "game.cannot_gain" {
		t.Errorf("WithMessage verdict = %+v, want template game.cannot_gain", v)
	}

	// Paths of the wrong type or that select nothing fail closed.
	noCard := buildLegalFixture(t, "countsNoActiveCard")
	if v := pred.Evaluate(noCard.context(0)); v.Outcome != legal.Unknown {
		t.Errorf("no active card: verdict = %+v, want Unknown", v)
	}
	notBoard := resolvePredicateForTest(t, legal.MayMoveCountsTo("game.Deck", "player.Purse", gain))
	if v := notBoard.Evaluate(fixture.context(0)); v.Outcome != legal.Unknown {
		t.Errorf("a stack as the source board: verdict = %+v, want Unknown", v)
	}

	if _, err := resolveSpecViaRegistry(legal.Spec{Name: "mayMoveCountsTo", Args: []string{"game.Bank", "player.Purse"}}, legal.DefaultConstructors(), nil); err == nil {
		t.Error("two args were accepted")
	}
}
