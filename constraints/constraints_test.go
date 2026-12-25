package constraints_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/constraints"
	"github.com/jkomoros/boardgame/constraints/internal/onlytest"
	"github.com/jkomoros/boardgame/examples/checkers"
	"github.com/jkomoros/boardgame/examples/tictactoe"
	"github.com/jkomoros/boardgame/storage/memory"
	"github.com/workfit/tester/assert"
)

func newTestGame(t *testing.T) *boardgame.Game {
	t.Helper()
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), memory.NewStorageManager())
	assert.For(t).ThatActual(err).IsNil()
	game, err := manager.NewDefaultGame()
	assert.For(t).ThatActual(err).IsNil()
	manager.Internals().AllowMutableConstraints(game)
	return game
}

// getStack returns a mutable stack from the game or player state by name.
func getStack(st boardgame.ImmutableState, group string, name string, playerIdx int) boardgame.Stack {
	mutableSt := st.(boardgame.State)
	switch group {
	case "game":
		rs := mutableSt.GameState().ReadSetter()
		s, _ := rs.StackProp(name)
		return s
	case "player":
		rs := mutableSt.PlayerStates()[playerIdx].ReadSetter()
		s, _ := rs.StackProp(name)
		return s
	}
	return nil
}

func TestMaxNumComponents(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)

	assert.For(t).ThatActual(slots).IsNotNil()
	assert.For(t).ThatActual(p0Unused).IsNotNil()
	assert.For(t, "slots empty at start").ThatActual(slots.NumComponents()).Equals(0)
	assert.For(t, "player has tokens").ThatActual(p0Unused.NumComponents() > 0).Equals(true)

	slots.AddConstraint(constraints.MaxNumComponents(1))

	// First move should succeed.
	err := p0Unused.First().MoveTo(slots, slots.SizedStack().FirstSlot())
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(1)

	// Second should fail.
	nextSlot := -1
	for i := 0; i < slots.Len(); i++ {
		if slots.ComponentAt(i) == nil {
			nextSlot = i
			break
		}
	}
	assert.For(t, "found empty slot").ThatActual(nextSlot >= 0).Equals(true)

	err = p0Unused.First().MoveTo(slots, nextSlot)
	assert.For(t, "second move rejected").ThatActual(err).IsNotNil()
	assert.For(t, "still 1 component").ThatActual(slots.NumComponents()).Equals(1)
}

func TestSameConstraint(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)
	p1Unused := getStack(st, "player", "UnusedTokens", 1)

	// The "Value" property on playerToken distinguishes X from O.
	slots.AddConstraint(constraints.Same("Value"))

	// Move player 0's token (Value="X") in.
	err := p0Unused.First().MoveTo(slots, 0)
	assert.For(t).ThatActual(err).IsNil()

	// Move another of player 0's tokens in — same value → OK.
	err = p0Unused.First().MoveTo(slots, 1)
	assert.For(t).ThatActual(err).IsNil()

	// Move player 1's token (Value="O") — different → rejected.
	err = p1Unused.First().MoveTo(slots, 2)
	assert.For(t, "different value rejected").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(2)
}

func TestMaxDistinctValuesConstraint(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)
	p1Unused := getStack(st, "player", "UnusedTokens", 1)

	// Allow at most 1 distinct value for the "Value" property.
	slots.AddConstraint(constraints.MaxDistinctValues("Value", 1))

	err := p0Unused.First().MoveTo(slots, 0)
	assert.For(t).ThatActual(err).IsNil()

	err = p0Unused.First().MoveTo(slots, 1)
	assert.For(t).ThatActual(err).IsNil()

	// Different player's token — 2 distinct values > 1 → rejected.
	err = p1Unused.First().MoveTo(slots, 2)
	assert.For(t, "too many distinct values").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(2)
}

func TestUniqueConstraint(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)

	// All of player 0's tokens have the same Value ("X").
	// So constraints.Unique("Value") should reject the second one.
	slots.AddConstraint(constraints.Unique("Value"))

	err := p0Unused.First().MoveTo(slots, 0)
	assert.For(t).ThatActual(err).IsNil()

	err = p0Unused.First().MoveTo(slots, 1)
	assert.For(t, "duplicate value rejected").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(1)
}

func TestMaxNumComponentsConstructorParsing(t *testing.T) {
	c := constraints.MaxNumComponentsConstructor()
	assert.For(t).ThatActual(c.Name).Equals("max")

	constraint, err := c.Constructor([]string{"3"}, nil)
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(constraint).IsNotNil()

	_, err = c.Constructor([]string{"1", "2"}, nil)
	assert.For(t, "too many args").ThatActual(err).IsNotNil()

	_, err = c.Constructor([]string{"abc"}, nil)
	assert.For(t, "not an int").ThatActual(err).IsNotNil()
}

func TestDefaultConstructors(t *testing.T) {
	constructors := constraints.DefaultConstructors()
	assert.For(t).ThatActual(len(constructors)).Equals(5)

	names := make(map[string]bool)
	for _, c := range constructors {
		names[c.Name] = true
	}
	assert.For(t).ThatActual(names["max"]).Equals(true)
	assert.For(t).ThatActual(names["unique"]).Equals(true)
	assert.For(t).ThatActual(names["same"]).Equals(true)
	assert.For(t).ThatActual(names["maxdistinct"]).Equals(true)
	assert.For(t).ThatActual(names["only"]).Equals(true)
}

func newTestChest(t *testing.T) *boardgame.ComponentChest {
	t.Helper()
	manager, err := boardgame.NewGameManager(tictactoe.NewDelegate(), memory.NewStorageManager())
	assert.For(t).ThatActual(err).IsNil()
	return manager.Chest()
}

func TestPropPathValidation(t *testing.T) {
	chest := newTestChest(t)

	// --- UniqueConstructor ---
	uc := constraints.UniqueConstructor()

	// Valid property name should succeed.
	_, err := uc.Constructor([]string{"Value"}, chest)
	assert.For(t, "unique with valid prop").ThatActual(err).IsNil()

	// Typo should fail at construction time.
	_, err = uc.Constructor([]string{"Valeu"}, chest)
	assert.For(t, "unique with typo").ThatActual(err).IsNotNil()

	// Prefixed valid name should succeed.
	_, err = uc.Constructor([]string{"component.Value"}, chest)
	assert.For(t, "unique with component prefix").ThatActual(err).IsNil()

	// Prefixed typo should fail.
	_, err = uc.Constructor([]string{"component.Valeu"}, chest)
	assert.For(t, "unique with component prefix typo").ThatActual(err).IsNotNil()

	// Dynamic prefix with nonexistent prop should fail (tictactoe has no dynamic values).
	_, err = uc.Constructor([]string{"dynamic.Value"}, chest)
	assert.For(t, "unique with dynamic prefix on game without dynamic values").ThatActual(err).IsNotNil()

	// --- SameConstructor ---
	sc := constraints.SameConstructor()

	_, err = sc.Constructor([]string{"Value"}, chest)
	assert.For(t, "same with valid prop").ThatActual(err).IsNil()

	_, err = sc.Constructor([]string{"colour"}, chest)
	assert.For(t, "same with typo").ThatActual(err).IsNotNil()

	// --- MaxDistinctValuesConstructor ---
	mdc := constraints.MaxDistinctValuesConstructor()

	_, err = mdc.Constructor([]string{"Value", "2"}, chest)
	assert.For(t, "maxdistinct with valid prop").ThatActual(err).IsNil()

	_, err = mdc.Constructor([]string{"colour", "2"}, chest)
	assert.For(t, "maxdistinct with typo").ThatActual(err).IsNotNil()

	// --- nil chest should skip validation (programmatic use) ---
	_, err = uc.Constructor([]string{"anything"}, nil)
	assert.For(t, "unique with nil chest skips validation").ThatActual(err).IsNil()

	_, err = sc.Constructor([]string{"anything"}, nil)
	assert.For(t, "same with nil chest skips validation").ThatActual(err).IsNil()

	_, err = mdc.Constructor([]string{"anything", "3"}, nil)
	assert.For(t, "maxdistinct with nil chest skips validation").ThatActual(err).IsNil()
}

func TestExtendDefaults(t *testing.T) {
	custom := &boardgame.StackConstraintConstructor{
		Name: "custom",
		Constructor: func(args []string, chest *boardgame.ComponentChest) (boardgame.StackConstraint, error) {
			return nil, nil
		},
	}

	extended := constraints.ExtendDefaults(custom)
	assert.For(t, "extended length").ThatActual(len(extended)).Equals(6)
	assert.For(t, "custom is last").ThatActual(extended[5].Name).Equals("custom")

	// Verify DefaultConstructors is not mutated.
	assert.For(t, "defaults unchanged").ThatActual(len(constraints.DefaultConstructors())).Equals(5)
}

func newGameFor(t *testing.T, delegate boardgame.GameDelegate) *boardgame.Game {
	t.Helper()
	manager, err := boardgame.NewGameManager(delegate, memory.NewStorageManager())
	assert.For(t).ThatActual(err).IsNil()
	game, err := manager.NewDefaultGame()
	assert.For(t).ThatActual(err).IsNil()
	manager.Internals().AllowMutableConstraints(game)
	return game
}

// findComponent returns the first component in any of the stacks whose named
// property stringifies to want.
func findComponent(t *testing.T, prop string, want string, stacks ...boardgame.Stack) boardgame.ComponentInstance {
	t.Helper()
	for _, stack := range stacks {
		for _, c := range stack.Components() {
			if c == nil {
				continue
			}
			v, err := c.Values().Reader().Prop(prop)
			if err != nil {
				continue
			}
			if s, ok := v.(interface{ String() string }); ok && s.String() == want {
				return c
			}
			if i, ok := v.(int); ok && want == strconv.Itoa(i) {
				return c
			}
		}
	}
	t.Fatalf("no component with %s == %s", prop, want)
	return nil
}

func TestOnlyConstraintString(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)
	p1Unused := getStack(st, "player", "UnusedTokens", 1)

	slots.AddConstraint(constraints.Only("Value", "O"))
	assert.For(t, "slots empty at start").ThatActual(slots.NumComponents()).Equals(0)

	// Player 0's token (Value="X") is rejected even though the stack is
	// empty, which is where Only differs from Same.
	err := p0Unused.First().MoveTo(slots, 0)
	assert.For(t, "wrong value rejected on empty stack").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(0)

	err = p1Unused.First().MoveTo(slots, 0)
	assert.For(t, "right value accepted").ThatActual(err).IsNil()

	err = p0Unused.First().MoveTo(slots, 1)
	assert.For(t, "wrong value rejected on non-empty stack").ThatActual(err).IsNotNil()

	err = p1Unused.First().MoveTo(slots, 1)
	assert.For(t, "right value accepted again").ThatActual(err).IsNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(2)
}

func TestOnlyConstraintStringIsExact(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p1Unused := getStack(st, "player", "UnusedTokens", 1)

	// Non-enum properties compare their string form exactly: "o" is not "O".
	slots.AddConstraint(constraints.Only("Value", "o"))
	err := p1Unused.First().MoveTo(slots, 0)
	assert.For(t, "string comparison is case-sensitive").ThatActual(err).IsNotNil()
}

func TestOnlyConstraintMissingProperty(t *testing.T) {
	game := newTestGame(t)
	st := game.CurrentState()

	slots := getStack(st, "game", "Slots", 0)
	p0Unused := getStack(st, "player", "UnusedTokens", 0)

	// A component without the property is rejected, not skipped (Same and
	// Unique would skip it).
	slots.AddConstraint(constraints.Only("Missing", "X"))
	err := p0Unused.First().MoveTo(slots, 0)
	assert.For(t, "component lacking the property rejected").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(slots.NumComponents()).Equals(0)
}

func TestOnlyConstraintNilProposed(t *testing.T) {
	// A nil proposed entry is no component at all, and is skipped.
	err := constraints.Only("Value", "X")(nil, []boardgame.ImmutableComponentInstance{nil}, nil)
	assert.For(t).ThatActual(err).IsNil()
}

// TestOnlyConstraintEnum uses checkers, whose tokens have an enum Color with
// members "Black" and "Red", and the programmatic (no chest) form.
func TestOnlyConstraintEnum(t *testing.T) {
	for _, literal := range []string{"black", "Black", "BLACK", "0"} {
		game := newGameFor(t, checkers.NewDelegate())
		st := game.CurrentState()

		spaces := getStack(st, "game", "Spaces", 0)
		unused := getStack(st, "game", "UnusedTokens", 0)
		captured := getStack(st, "player", "CapturedTokens", 0)
		assert.For(t, literal).ThatActual(captured.NumComponents()).Equals(0)

		black := findComponent(t, "Color", "Black", spaces, unused)
		blackKey, err := black.Values().Reader().ImmutableEnumProp("Color")
		assert.For(t, literal).ThatActual(err).IsNil()
		if literal == "0" && blackKey.Value() != 0 {
			// The integer form names whatever key black has.
			literal = strconv.Itoa(int(blackKey.Value()))
		}

		captured.AddConstraint(constraints.Only("Color", literal))

		err = findComponent(t, "Color", "Red", spaces, unused).MoveToFirstSlot(captured)
		assert.For(t, literal+": red rejected on empty stack").ThatActual(err).IsNotNil()
		assert.For(t, literal).ThatActual(captured.NumComponents()).Equals(0)

		err = black.MoveToFirstSlot(captured)
		assert.For(t, literal+": black accepted").ThatActual(err).IsNil()
		assert.For(t, literal).ThatActual(captured.NumComponents()).Equals(1)
	}

	// With no chest a non-member literal cannot be caught at construction; it
	// simply never matches.
	game := newGameFor(t, checkers.NewDelegate())
	st := game.CurrentState()
	spaces := getStack(st, "game", "Spaces", 0)
	unused := getStack(st, "game", "UnusedTokens", 0)
	captured := getStack(st, "player", "CapturedTokens", 0)
	captured.AddConstraint(constraints.Only("Color", "purple"))
	for _, color := range []string{"Black", "Red"} {
		err := findComponent(t, "Color", color, spaces, unused).MoveToFirstSlot(captured)
		assert.For(t, "non-member literal rejects "+color).ThatActual(err).IsNotNil()
	}
}

func TestOnlyConstructor(t *testing.T) {
	oc := constraints.OnlyConstructor()
	assert.For(t).ThatActual(oc.Name).Equals("only")

	checkersManager, err := boardgame.NewGameManager(checkers.NewDelegate(), memory.NewStorageManager())
	assert.For(t).ThatActual(err).IsNil()
	checkersChest := checkersManager.Chest()

	tests := []struct {
		description string
		chest       *boardgame.ComponentChest
		args        []string
		errContains string
	}{
		{"no args", nil, nil, "exactly 2"},
		{"one arg", nil, []string{"Color"}, "exactly 2"},
		{"three args", nil, []string{"Color", "black", "red"}, "exactly 2"},
		{"nil chest skips validation", nil, []string{"anything", "whatever"}, ""},
		{"string prop", newTestChest(t), []string{"Value", "X"}, ""},
		{"string prop typo", newTestChest(t), []string{"Valeu", "X"}, "does not exist"},
		{"enum member", checkersChest, []string{"Color", "black"}, ""},
		{"enum member, other case", checkersChest, []string{"Color", "BLACK"}, ""},
		{"enum member, prefixed", checkersChest, []string{"component.Color", "Red"}, ""},
		{"enum non-member", checkersChest, []string{"Color", "purple"}, "not a value in enum"},
		{"dynamic bool prop", checkersChest, []string{"Crowned", "true"}, ""},
		{"dynamic bool prop, prefixed", checkersChest, []string{"dynamic.Crowned", "false"}, ""},
		{"prop only on the other side of the prefix", checkersChest, []string{"dynamic.Color", "black"}, "does not exist"},
	}

	for _, test := range tests {
		constraint, err := oc.Constructor(test.args, test.chest)
		if test.errContains == "" {
			assert.For(t, test.description).ThatActual(err).IsNil()
			assert.For(t, test.description).ThatActual(constraint == nil).Equals(false)
			continue
		}
		if err == nil {
			t.Errorf("%s: expected an error containing %q, got none", test.description, test.errContains)
			continue
		}
		if !strings.Contains(err.Error(), test.errContains) {
			t.Errorf("%s: expected an error containing %q, got %q", test.description, test.errContains, err.Error())
		}
	}
}

// TestOnlyConstructorAmbiguity uses a chest where "Type" is one enum on the
// cubes deck and another on the medals deck, "Grade" is an enum on medals and
// a string on labels, and "Weight" is an int on cubes and a string on labels.
func TestOnlyConstructorAmbiguity(t *testing.T) {
	manager, err := boardgame.NewGameManager(onlytest.NewDelegate(onlytest.VariantAllDecks), memory.NewStorageManager())
	assert.For(t).ThatActual(err).IsNil()
	chest := manager.Chest()
	oc := constraints.OnlyConstructor()

	tests := []struct {
		description string
		args        []string
		errContains string
	}{
		{"member of the same name in both enums", []string{"Type", "gold"}, ""},
		{"member of only one of the enums", []string{"Type", "iron"}, "not a value in enum"},
		{"integer key naming different members", []string{"Type", "1"}, "ambiguous"},
		{"enum on one deck, string on another", []string{"Grade", "silver"}, "ambiguous"},
		{"int on one deck, string on another", []string{"Weight", "3"}, ""},
	}

	for _, test := range tests {
		_, err := oc.Constructor(test.args, chest)
		if test.errContains == "" {
			assert.For(t, test.description).ThatActual(err).IsNil()
			continue
		}
		if err == nil {
			t.Errorf("%s: expected an error containing %q, got none", test.description, test.errContains)
			continue
		}
		if !strings.Contains(err.Error(), test.errContains) {
			t.Errorf("%s: expected an error containing %q, got %q", test.description, test.errContains, err.Error())
		}
	}
}

// TestOnlyStructTag proves the only(...) tag is wired through NewGameManager
// onto the inflated stacks of a real game state.
func TestOnlyStructTag(t *testing.T) {
	game := newGameFor(t, onlytest.NewDelegate(onlytest.VariantValid))
	st := game.CurrentState()

	supply := getStack(st, "game", "Supply", 0)
	blanks := getStack(st, "game", "Blanks", 0)
	ironBowl := getStack(st, "game", "IronBowl", 0)
	goldBowl := getStack(st, "game", "GoldBowl", 0)
	heavy := getStack(st, "game", "Heavy", 0)

	assert.For(t).ThatActual(supply.NumComponents()).Equals(4)
	assert.For(t).ThatActual(ironBowl.NumComponents()).Equals(0)

	// `stack:"cubes,only(Type,iron)"`
	err := findComponent(t, "Type", "Gold", supply).MoveToFirstSlot(ironBowl)
	assert.For(t, "gold rejected by empty iron bowl").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(ironBowl.NumComponents()).Equals(0)

	err = findComponent(t, "Type", "Iron", supply).MoveToFirstSlot(ironBowl)
	assert.For(t, "iron accepted by iron bowl").ThatActual(err).IsNil()
	assert.For(t).ThatActual(ironBowl.NumComponents()).Equals(1)

	// `stack:"cubes,only(component.Type,GOLD)"`
	err = findComponent(t, "Type", "Iron", supply).MoveToFirstSlot(goldBowl)
	assert.For(t, "iron rejected by empty gold bowl").ThatActual(err).IsNotNil()

	err = findComponent(t, "Type", "Gold", supply).MoveToFirstSlot(goldBowl)
	assert.For(t, "gold accepted by gold bowl").ThatActual(err).IsNil()

	// `stack:"cubes,only(Weight,3)"`: an int compares by its string form.
	// What is left in supply is one iron and one gold cube, both of weight 5.
	err = findComponent(t, "Weight", "5", supply).MoveToFirstSlot(heavy)
	assert.For(t, "weight 5 rejected").ThatActual(err).IsNotNil()

	err = findComponent(t, "Weight", "3", ironBowl).MoveToFirstSlot(heavy)
	assert.For(t, "weight 3 accepted").ThatActual(err).IsNil()
	assert.For(t).ThatActual(heavy.NumComponents()).Equals(1)

	// A blank has no Type. Whether the deck mismatch or the constraint
	// refuses it first, it must not get in.
	err = blanks.First().MoveToFirstSlot(ironBowl)
	assert.For(t, "component without the property rejected").ThatActual(err).IsNotNil()
	assert.For(t).ThatActual(ironBowl.NumComponents()).Equals(0)
}

// TestOnlyStructTagBootErrors checks that a malformed only(...) tag fails
// NewGameManager rather than surfacing during play.
func TestOnlyStructTagBootErrors(t *testing.T) {
	tests := []struct {
		description string
		variant     onlytest.Variant
		errContains string
	}{
		{"wrong argument count", onlytest.VariantArgCount, "exactly 2"},
		{"value not in the enum", onlytest.VariantNonMember, "not a value in enum"},
		{"misspelled property", onlytest.VariantBadProp, "does not exist"},
		{"value ambiguous across decks", onlytest.VariantAmbiguous, "ambiguous"},
	}

	for _, test := range tests {
		_, err := boardgame.NewGameManager(onlytest.NewDelegate(test.variant), memory.NewStorageManager())
		if err == nil {
			t.Errorf("%s: expected NewGameManager to fail", test.description)
			continue
		}
		if !strings.Contains(err.Error(), test.errContains) {
			t.Errorf("%s: expected an error containing %q, got %q", test.description, test.errContains, err.Error())
		}
	}
}
