package constraints

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jkomoros/boardgame"
	"github.com/jkomoros/boardgame/enum"
	"github.com/jkomoros/boardgame/errors"
)

// Only returns a StackConstraint that rejects a move unless every proposed
// component's named property equals value. Unlike Same, which lets the first
// component into an empty stack establish the value, Only pins the value up
// front, so it holds on an empty stack too: a stack tagged only(Type,iron)
// never accepts a gold cube, however it came to be empty.
//
// A proposed component that does not have the property at all is REJECTED,
// not skipped. (Same and Unique skip such components, but skipping here would
// make only(Type,iron) admit anything that has no Type.) A nil entry in
// proposed is no component being inserted, so there is nothing to judge and
// it is skipped, as the other constraints do.
//
// Only the proposed components are judged. Components already in the stack
// are not re-examined: constraints guard insertions, and paths that bypass
// them (such as DistributeComponentToStarterStack during setup) are not
// retroactively policed.
//
// How value is compared depends on the property's type:
//   - For an enum property, value names a member of that property's enum. It
//     is resolved with the enum's ValueFromString, so it is case-insensitive
//     ("iron" matches the member "Iron") and the member's integer key is also
//     accepted; the comparison is then between enum values. A value that is
//     not a member of the component's enum never matches.
//   - For every other property the fmt.Sprintf("%v") form must equal value
//     exactly: ints as "3", bools as "true", strings case-sensitively.
//
// Called directly, Only validates nothing up front; see OnlyConstructor for
// the checks a struct tag gets when the game manager is created.
func Only(propPath string, value string) boardgame.StackConstraint {
	return func(dest boardgame.ImmutableStack, proposed []boardgame.ImmutableComponentInstance, state boardgame.ImmutableState) error {
		for _, c := range proposed {
			if c == nil {
				continue
			}
			raw, ok := resolvePropRaw(c, propPath)
			if !ok {
				return errors.New("component has no property " + propPath + ", but only " + value + " is allowed")
			}
			if ev, isEnum := raw.(enum.ImmutableVal); isEnum && ev != nil && ev.Enum() != nil {
				key := ev.Enum().ValueFromString(value)
				if key == enum.IllegalValue {
					return errors.New("property " + propPath + " is " + ev.String() + ", and " + value + " is not a value in enum " + ev.Enum().Name())
				}
				if ev.Value() != key {
					return errors.New("property " + propPath + " is " + ev.String() + ", but only " + ev.Enum().String(key) + " is allowed")
				}
				continue
			}
			if actual := fmt.Sprintf("%v", raw); actual != value {
				return errors.New("property " + propPath + " is " + actual + ", but only " + value + " is allowed")
			}
		}
		return nil
	}
}

// OnlyConstructor returns a StackConstraintConstructor for use in struct
// tags. Usage: only(propPath,value), for example
//
//	IronBowl boardgame.Stack `stack:"cubes,only(Type,iron)"`
//
// The tag grammar splits arguments on commas and has no quoting, so in a tag
// the value cannot contain ',' or ')' and surrounding whitespace is trimmed.
// A value that needs those can be given to Only directly and attached with
// Stack.AddConstraint.
//
// When the game manager is created the constructor fails, and so
// NewGameManager fails, if:
//   - propPath names a property that no deck's components have;
//   - the property is an enum and value is not a member of it;
//   - the property name means different things on different decks, so that
//     value is ambiguous. The constructor is not told which deck the stack
//     holds, so it looks at every deck that has the property: it is an error
//     for the property to be an enum on one deck and a non-enum on another
//     (one compares members case-insensitively, the other strings exactly),
//     or for value to resolve to differently named members of different
//     enums (as an integer key can). The same member name in several enums
//     is fine. Narrow the path with a "component." or "dynamic." prefix,
//     rename a property, or use Only programmatically to get past this.
//
// With a nil chest none of this is checked, and value is simply compared as
// Only describes each time the constraint runs.
func OnlyConstructor() *boardgame.StackConstraintConstructor {
	return &boardgame.StackConstraintConstructor{
		Name: "only",
		Constructor: func(args []string, chest *boardgame.ComponentChest) (boardgame.StackConstraint, error) {
			if len(args) != 2 {
				return nil, errors.New("only constraint requires exactly 2 arguments: only(propPath,value)")
			}
			if err := validatePropPath(args[0], chest); err != nil {
				return nil, errors.New("only constraint: " + err.Error())
			}
			if err := validateOnlyValue(args[0], args[1], chest); err != nil {
				return nil, errors.New("only constraint: " + err.Error())
			}
			return Only(args[0], args[1]), nil
		},
	}
}

// validateOnlyValue checks that value means one thing for propPath across
// every deck that has the property. Like validatePropPath it inspects one
// representative component per deck, and it mirrors resolvePropRaw's order:
// for an unprefixed path a deck's component values shadow its dynamic values.
func validateOnlyValue(propPath string, value string, chest *boardgame.ComponentChest) error {
	if chest == nil {
		return nil
	}

	prefix, propName := splitPropPath(propPath)

	deckNames := append([]string(nil), chest.DeckNames()...)
	sort.Strings(deckNames)

	// The first deck on which the property is an enum, the member value
	// resolved to there (if its enum could be inspected), and the first deck
	// on which the property is not an enum.
	var enumDeck, member, memberDeck, plainDeck string

	for _, deckName := range deckNames {
		deck := chest.Deck(deckName)
		if deck == nil {
			continue
		}
		var reader boardgame.PropertyReader
		if prefix != "dynamic" {
			reader = deckComponentPropReader(deck, propName)
		}
		if reader == nil && prefix != "component" {
			reader = deckDynamicPropReader(deck, propName, chest)
		}
		if reader == nil {
			continue
		}
		if reader.Props()[propName] != boardgame.TypeEnum {
			if plainDeck == "" {
				plainDeck = deckName
			}
			continue
		}
		if enumDeck == "" {
			enumDeck = deckName
		}
		val, err := reader.ImmutableEnumProp(propName)
		if err != nil || val == nil || val.Enum() == nil {
			// The enum is not attached yet (as on freshly constructed
			// dynamic values), so membership is left to check time.
			continue
		}
		key := val.Enum().ValueFromString(value)
		if key == enum.IllegalValue {
			return fmt.Errorf("%q is not a value in enum %q (property %s on deck %q)", value, val.Enum().Name(), propPath, deckName)
		}
		name := val.Enum().String(key)
		if memberDeck == "" {
			member, memberDeck = name, deckName
			continue
		}
		if !strings.EqualFold(name, member) {
			return fmt.Errorf("value %q is ambiguous for property %s: it means %q on deck %q but %q on deck %q", value, propPath, member, memberDeck, name, deckName)
		}
	}

	if enumDeck != "" && plainDeck != "" {
		return fmt.Errorf("value %q is ambiguous for property %s: the property is an enum on deck %q but not on deck %q", value, propPath, enumDeck, plainDeck)
	}
	return nil
}
