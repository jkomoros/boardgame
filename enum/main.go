/*
Package enum allows you to represent enum values.

In a number of cases you have a property that can only have a handful of
possible values. You want to verify that the value is always one of those legal
values, and make sure that you can compare it to a known constant so you can
make sure you don't have a typo at compile time instead of run time. It's also
nice to have them have an order in many cases, and to be serialized with the
string value so it's easier to read.

Enums are useful for this case. A [Set] contains multiple enums, and you can
create a [Val] which can be used as a property on a PropertyReader object.

The idiomatic way to create an enum is the following.

In components.go:

		const (
			colorRed = iota
			colorBlue
			colorGreen
	    )

	    const (
	        cardSpade = iota
	        cardHeart
	        cardDiamond
	        cardClub
	    )

	    var enums = enum.NewSet()

	    var colorEnum = enums.MustAdd("color", map[enum.EnumKey]string{
	        colorRed: "Red",
	        colorBlue: "Blue",
	        colorGreen: "Green",
	    })

	    var cardEnum = enums.MustAdd("card", map[enum.EnumKey]string{
	        cardSpade: "Spade",
	        cardHeart: "Heart",
	        cardDiamond: "Diamond",
	        cardClub: "Club",
	    })

And then in your main.go:

	func (g *GameDelegate) EmptyGameState() boardgame.ConfigurableSubState {

	    //You could also just return a zero-valued struct if you used struct
	    //tags for the enum. See the Constructors section of boardgame package
	    //doc for more.
	    return &gameState{
	        MyIntProp: 0,
	        MyColorEnumProp: colorEnum.NewVal(),
	    }
	}

	func (g *GameDelegate) ConfigureEnums() *enum.Set {
	    return enums
	}

This is a fair bit of boilerplate to inlude in your components.go. You can use
the `boardgame-util codegen` tool to generate the repetitive boilerplate for
you.

Instead of the above code for components.go, you'd instead only include the
following:

	//boardgame:codegen
	const (
	    colorRed = iota
	    colorBlue
	    colorGreen
	)

	//boardgame:codegen
	const (
	    cardSpade = iota
	    cardHeart
	    cardDiamond
	    cardClub
	)

Then, the rest of the example code shown above in components.go would be
automatically generated, including the ConfigureEnums definition on the structs
in your package that appear to be your game delegate, if you don't have your own
definition of that method. The longest common prefix for each name in the
constant block would be used as the name of the enum. codegen has more options
for controlling the precise way the enums are created; see codegen's package doc
for more information.

# Ranged Enums

You can also create [RangeEnum] values. These are just normal enums, but with a
multi-index enumeration translated to and from string values in a known way.

When you create RangeEnums, you don't use codegen, because the values are
created for you with only minimal configuration.

[Set.AddRange] returns a [RangeEnum] directly. If you have a normal [Enum], you can
use [Enum.RangeEnum] to get access to the [RangeEnum], if valid, or nil otherwise.
Generally you should store [RangeVal] directly in your structs if it's a range
value, so you don't have to up-convert.

# Tree Enums

You can also create [TreeEnum] values. These are just normal enums, but that
additionally encode a tree structure on top of the values. A tree enum always
has value 0 as the root node, with string value "", and that all other nodes
have at the top of their ancestor chain.

A common use for Tree Enums is for the Phase enum in your game state, allowing
there to be sets of sub-phases that the game is in.

Tree Enum values can be either branches (has 1 or more children) or leaves (have
no children). Typically a branch node means "all of the values below me," while
a leaf node means "precisely this value". In some contexts it only makes sense
for the value to be set to a leaf node. For example, if the PhaseEnum in your
game is a [TreeEnum], then the state will refuse to be saved if the value is not a
leaf value. [TreeEnum.BranchDefaultValue] is the best way to get the default leaf value
within a sub-tree.

# Creating Tree Enums with boardgame-util codegen

`boardgame-util codegen` is able to make TreeEnums for you automatically.

The signal to create a TreeEnum is that you have an item in your enum whose
string value evaluates to "". (Theoretically the int value of that "" node
should also be 0, but the actual constant value for constants in Enums is
currently ignored due to #631).

	//boardgame:codegen
	const (
	  //Because the next item's string value is "" (there is no text beyond the shared prefix), this will be a tree enum
	  phase = iota
	  phaseRed
	  phaseBlue
	)

Creates a TreeEnum shaped like:

	""
	  Red
	  Blue

Branch nodes are created based on the implicit ordering and structure of the
final string values, splitting at "> " as the delimeter:

	//boardgame:codegen
	const (
	  phase = iota
	  phaseRed
	  //display:"Red > Circle"
	  phaseRedCircle
	  phaseBlue
	  //display:"Blue > Circle"
	  phaseBlueCircle
	)

Creates:

	""
	  Red
	    Circle
	  Blue
	    Circle

Of course, writing the display name is annoying, so if the name of the const has
has an underscore `010` then it will be interpreted as " > " when creating the
string value:

	//boardgame:codegen
	const (
	  phase = iota
	  phaseRed
	  //Next line's string value is "Red > Circle"
	  phaseRed010Circle
	  phaseBlue
	  phaseBlue010Circle
	)

Creates:

	""
	  Red
	    Circle
	  Blue
	    Circle

If there are node names that are implied but not explicitly created in your
code, codegen will define a reasonably-named global constant automatically.

	//boardgame:codegen
	const (
	    phase = iota
	    //phaseRed is not explicitly created, but it is implied by
	    //phaseRed010Circle; PhaseRed will be created
	    phaseRed10Circle
	)

Creates:

	""
	    Red
	        Circle

Supplying underscores in constant names is ugly and error-prone. codegen will
automatically create tree breaks at word boundaries, combining multiple words in
a row into one node if it makes sense. It will continue to create implied nodes
if necessary. This almost always does what you want and means that you can skip
including "010" in your constant names. There's one exception: if you have a node
with a single child (e.g. "Blue" with a single child of "Green"), codegen by
default will combine those into one multi-word node: "Blue Green". If you don't
want that to happen, just be explicit about the node break, either with a
display value that includes the delimiter there, or by using the underscore.

	//boardgame:codegen
	const (
	    phase = iota
	    phaseBlueGreen
	    //phaseBlueGreenOne is implied; a constant named phaseBlueGreenOne
	    //will be created
	    phaseBlueGreenOneA
	    phaseBlueGreenOneB
	    //The next item will result in a single child named "Two A"
	    phaseBlueGreenTwoA
	    //The next item will result in a child of Three followed by a child of
	    //A since there's an explicit tree break.
	    phaseBlueGreenThree010A
	)

Creates:

	""
	    Blue Green
	        One
	            A
	            B
	        Two A
	        Three
	            A
*/
package enum

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

// EnumKey is a defined type based on int, used for all enum values (keys).
// This provides clarity in APIs and prevents accidentally mixing up enum keys
// with other integer values.
type EnumKey int

// Int returns the underlying int value of the EnumKey. This is a convenience
// to avoid the casting noise of int(key) at call sites.
func (e EnumKey) Int() int { return int(e) }

// IllegalValue is the senitnel value that will be returned for illegal values.
const IllegalValue EnumKey = math.MaxInt64

const rangedValueSeparator = "_"

// Set is a set of enums where each Enum's values are unique. Normally you will
// create one in your package, add enums to it during initalization, and then use
// it for all managers you create.
type Set struct {
	finished atomic.Bool
	enums    map[string]Enum
}

// Presentation is optional per-value display data that a game may attach to an
// enum with [Set.SetPresentation]. It exists so a game declares how a value
// looks exactly once, next to the enum itself, instead of hand-copying the
// enum's values into its client and keying art or colors on a display string
// that silently breaks the moment the string changes.
//
// Every field is optional. An enum that attaches no presentation stores
// nothing, serializes nothing extra, and generates nothing extra into its
// client types.
type Presentation struct {
	//Label is a human-readable label for the value. When empty the enum's own
	//string value (see [Enum.String]) is the label, which is what you want for
	//almost every enum. Set it when the string value is not what a player
	//should read: a tree enum whose string value is the whole path
	//("Red > Circle"), or a ranged enum whose string value is an index pair
	//("3_4").
	Label string
	//Description is a longer human-readable explanation of the value,
	//typically the rules text a client shows in a legend or tooltip. Empty
	//when there is nothing more to say than the label.
	Description string
	//CSSColor is a CSS color string for this value, e.g. "#ff0000" or
	//"rebeccapurple". A client can hang it on a custom property instead of
	//writing one CSS rule per value.
	CSSColor string
	//Art is a path or URL to an image representing this value, relative to
	//the game's client folder unless it starts with "/" or a scheme.
	Art string
}

// Zero returns true if no presentation data at all was provided for the value.
func (p Presentation) Zero() bool {
	return p == Presentation{}
}

// Enum is a named set of values within a set. Get a new one with
// enumSet.Add(). It's an interface to better support anonymous-embedding
// scenarios.
type Enum interface {
	//Values returns all values that are in this enum--all values for which
	//enum.Valid(val) would return true, in ascending EnumKey order. Because
	//the idiomatic enum is declared with iota, that is the order the values
	//were declared in.
	Values() []EnumKey
	//Presentation returns the optional per-value display data attached with
	//[Set.SetPresentation]. Returns the zero Presentation if none was
	//attached, or if val is not valid for this enum.
	Presentation(val EnumKey) Presentation
	//HasPresentation returns true if any value in this enum has non-zero
	//presentation data attached.
	HasPresentation() bool
	//DefaultValue returns the default value for this enum (the lowest valid
	//value in it). TreeEnums will instead return BranchDefaultValue for 0, to
	//ensure that the DefaultValue is a leaf.z
	DefaultValue() EnumKey
	//RandomValue returns a random value that is Valid() for this enum. r is
	//the source of randomness to use; almost always a good idea to pass
	//state.Rand() so the calculations can be deterministic. If r is nil a
	//fallback will be used.
	RandomValue(r *rand.Rand) EnumKey
	//MaxValue is the highest valid integer value in the enum. Note that values
	//need not be sequential, so this number might be very different than
	//len(Values()) - 1.
	MaxValue() EnumKey
	//Valid returns whether the given value is a valid member of this enum.
	Valid(val EnumKey) bool
	//String returns the string value associated with the given value.
	String(val EnumKey) string
	//Name returns the name of this enum; if set is the set this enum is part of,
	//set.Enum(enum.Name()) == enum will be true.
	Name() string
	//ValueFromString returns the enum value that corresponds to the given string,
	//or IllegalValue if no value has that string.
	ValueFromString(in string) EnumKey
	//NewVal returns an enum.Val that is permanently set to the provided
	//val. If that value is not valid for this enum, it will error.
	NewImmutableVal(val EnumKey) (ImmutableVal, error)
	NewVal() Val
	//NewMutableVal returns a new EnumValue associated with this enum, set to the
	//Enum's DefaultValue to start.
	//NewDefaultVal is a convenience shortcut for creating a new const that is
	//set to the default value, which is moderately common enough that it makes
	//sense to do it without the possibility of errors.
	NewDefaultVal() ImmutableVal

	//MustNewVal is like NewVal, but if it would have errored it panics
	//instead. It's convenient for initial set up where the whole app should fail
	//to startup if it can't be configured anyway, and dealing with errors would
	//be a lot of boilerplate.
	MustNewImmutableVal(val EnumKey) ImmutableVal
	MustNewVal(val EnumKey) Val

	//NewEnumSlice returns a new empty EnumSlice associated with this enum.
	NewEnumSlice() EnumSlice

	//NewMembershipSet returns a new MembershipSet for this enum containing
	//the given members.
	NewMembershipSet(members ...EnumKey) MembershipSet

	//SubsetOf returns true if every EnumKey in this enum is also present in
	//other, and the string values for each EnumKey are the same.
	SubsetOf(other Enum) bool

	//RangeEnum will return a version of this Enum that satisifies the
	//RangeEnum interface, if possible, nil otherwise.
	RangeEnum() RangeEnum

	//TreeEnum will return a version of this Enum that satisfies the TreeEnum
	//interface, if possible, nil otherwise.
	TreeEnum() TreeEnum
}

// enum is the underlying type we use to implement Enum.
type enum struct {
	name         string
	values       map[EnumKey]string
	defaultValue EnumKey
	maxValue     EnumKey
	dimensions   []int
	//parents is the direct map passed to us to start.
	parents map[EnumKey]EnumKey
	//children is created based on the parents map we got.
	children map[EnumKey][]EnumKey
	//presentation is optional per-value display data. Nil unless the game
	//attached any, so an enum that wants none costs nothing.
	presentation map[EnumKey]Presentation
}

// variable is the underlying type we'll return for both Value and Constant.
type variable struct {
	enum Enum
	val  EnumKey
}

// ImmutableVal is an instantiation of an Enum that cannot be changed. You retrieve it
// from enum.NewImmutableVal(val).
type ImmutableVal interface {
	Enum() Enum
	Value() EnumKey
	String() string
	ImmutableCopy() ImmutableVal
	Copy() Val
	Equals(other ImmutableVal) bool

	//ImmutableRangeVal will return a version of this Val that implements RangeVal(),
	//if that's possible, nil otherwise.≈
	ImmutableRangeVal() ImmutableRangeVal

	//ImmutableTreeVAl will return a version of this Val that implements
	//TreeVal, if that's possible, nil otherwise.
	ImmutableTreeVal() ImmutableTreeVal
}

// Val is an instantiation of a value that must be set to a value in the given
// enum. You retrieve one from enum.NewMutableVal().
type Val interface {
	ImmutableVal
	//SetValue changes the value. Returns true if successful. Will fail if the
	//value is locked or the val you want to set is not a valid number for the
	//enum this value is associated with.
	SetValue(val EnumKey) error
	//SetStringValue sets the value to the value associated with that string.
	SetStringValue(str string) error

	//RangeVal returns a version of this Val that implements RangeVal, if
	//that's posisble, nil otherwise.
	RangeVal() RangeVal

	//TreeVal returns a version of this Val that implements TreeVal, if that's
	//possible, nil otherwise.
	TreeVal() TreeVal
}

// ImmutableEnumSlice is an immutable slice of enum values associated with a
// particular enum. It is the read-only counterpart of EnumSlice.
type ImmutableEnumSlice interface {
	//Enum returns the Enum this slice is associated with.
	Enum() Enum
	//Values returns a copy of all values in the slice.
	Values() []EnumKey
	//Len returns the number of elements in the slice.
	Len() int
	//Value returns the value at index i. Panics if i is out of range.
	Value(i int) EnumKey
	//ImmutableCopy returns an immutable copy of this slice.
	ImmutableCopy() ImmutableEnumSlice
	//Copy returns a mutable copy of this slice.
	Copy() EnumSlice
}

// EnumSlice is a mutable slice of enum values associated with a particular
// enum. Get one from an Enum's NewEnumSlice method.
type EnumSlice interface {
	ImmutableEnumSlice
	//SetValues replaces the entire contents of the slice with vals. Returns
	//an error if any value is not valid for this enum (in that case the
	//slice is not modified).
	SetValues(vals []EnumKey) error
	//SetValue sets the value at index i. Panics if i is out of range.
	//Returns an error if val is not valid for this enum.
	SetValue(i int, val EnumKey) error
	//Append adds values to the end of the slice. Returns an error if any
	//value is not valid for this enum (in that case the slice is not
	//modified).
	Append(vals ...EnumKey) error
	//Truncate shortens the slice to the given length. Panics if length is
	//negative or greater than Len().
	Truncate(length int)
}

// enumSlice is the unexported implementation of ImmutableEnumSlice and
// EnumSlice.
type enumSlice struct {
	enum Enum
	vals []EnumKey
}

func (e *enumSlice) Enum() Enum {
	return e.enum
}

func (e *enumSlice) Values() []EnumKey {
	result := make([]EnumKey, len(e.vals))
	copy(result, e.vals)
	return result
}

func (e *enumSlice) Len() int {
	return len(e.vals)
}

func (e *enumSlice) Value(i int) EnumKey {
	return e.vals[i]
}

func (e *enumSlice) ImmutableCopy() ImmutableEnumSlice {
	result := make([]EnumKey, len(e.vals))
	copy(result, e.vals)
	return &enumSlice{
		enum: e.enum,
		vals: result,
	}
}

func (e *enumSlice) Copy() EnumSlice {
	result := make([]EnumKey, len(e.vals))
	copy(result, e.vals)
	return &enumSlice{
		enum: e.enum,
		vals: result,
	}
}

func (e *enumSlice) SetValues(vals []EnumKey) error {
	if e.enum != nil {
		for _, v := range vals {
			if !e.enum.Valid(v) {
				return errors.New("value " + strconv.Itoa(int(v)) + " is not valid for this enum")
			}
		}
	}
	result := make([]EnumKey, len(vals))
	copy(result, vals)
	e.vals = result
	return nil
}

func (e *enumSlice) SetValue(i int, val EnumKey) error {
	if e.enum != nil && !e.enum.Valid(val) {
		return errors.New("value " + strconv.Itoa(int(val)) + " is not valid for this enum")
	}
	e.vals[i] = val
	return nil
}

func (e *enumSlice) Append(vals ...EnumKey) error {
	if e.enum != nil {
		for _, v := range vals {
			if !e.enum.Valid(v) {
				return errors.New("value " + strconv.Itoa(int(v)) + " is not valid for this enum")
			}
		}
	}
	e.vals = append(e.vals, vals...)
	return nil
}

func (e *enumSlice) Truncate(length int) {
	e.vals = e.vals[:length]
}

// MarshalJSON marshals the enum slice as a JSON array of string values for
// readability, similar to how Val marshals as a string.
func (e *enumSlice) MarshalJSON() ([]byte, error) {
	strs := make([]string, len(e.vals))
	for i, v := range e.vals {
		strs[i] = e.enum.String(v)
	}
	return json.Marshal(strs)
}

// UnmarshalJSON expects a JSON array of string values. Each string must
// correspond to a valid value in this enum.
func (e *enumSlice) UnmarshalJSON(blob []byte) error {
	var strs []string
	if err := json.Unmarshal(blob, &strs); err != nil {
		return err
	}
	vals := make([]EnumKey, len(strs))
	for i, str := range strs {
		val := e.enum.ValueFromString(str)
		if val == IllegalValue {
			return errors.New("string value " + str + " had no enum in the value")
		}
		vals[i] = val
	}
	e.vals = vals
	return nil
}

// NewSet returns a new Set. Generally you'll call this once in a
// package and create the set during initalization.
func NewSet() *Set {
	return &Set{
		enums: make(map[string]Enum),
	}
}

// MustCombineSets wraps CombineEnumSets, but instead of erroring will
// panic. Useful for package-level declarations outside of init().
func MustCombineSets(sets ...*Set) *Set {
	result, err := CombineSets(sets...)
	if err != nil {
		panic("Couldn't combine sets: " + err.Error())
	}
	return result
}

// CombineSets returns a new EnumSet that contains all of the EnumSets
// combined into one. The individual enums will literally be the same as the
// enums from the provided sets, so enum equality will work.
func CombineSets(sets ...*Set) (*Set, error) {
	result := NewSet()
	for i, set := range sets {
		for _, enumName := range set.EnumNames() {
			enum := set.Enum(enumName)
			if err := result.addEnum(enumName, enum); err != nil {
				return nil, errors.New("Couldn't add the " + strconv.Itoa(i) + " enumset because " + enumName + " had error: " + err.Error())
			}
		}
	}
	return result, nil
}

// Finish finalizes an EnumSet so that no more enums may be added. After this
// is called it is safe to use this in a multi-threaded environment. Repeated
// calls do nothing. ComponenChest automatically calls Finish() on the set you
// pass it.
func (e *Set) Finish() {
	e.finished.Store(true)
}

// MarshalJSON marshals the enum set in a form appropriate for being transmitted
// to the client.
func (e *Set) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.enums)
}

// EnumNames returns a list of all names in the Enum.
func (e *Set) EnumNames() []string {
	var result []string
	for key := range e.enums {
		result = append(result, key)
	}
	return result
}

// Enum returns the Enum with the given name. In general you keep a reference to
// the enum yourself, but this is useful for programatically enumerating the
// enums.
func (e *Set) Enum(name string) Enum {
	return e.enums[name]
}

// MustAdd is like Add, but instead of an error it will panic if the enum
// cannot be added. This is useful for defining your enums at the package level
// outside of an init().
func (e *Set) MustAdd(enumName string, values map[EnumKey]string) Enum {
	result, err := e.Add(enumName, values)

	if err != nil {
		panic("Couldn't add to enumset: " + err.Error())
	}

	return result
}

/*
SetPresentation attaches optional per-value display data to the named enum in
this set, so a game declares how each value looks once, in Go, next to the enum
itself. The values reach the client through the generated client types, which
means a renderer never has to hand-copy the enum's values or key art on a
display string.

Presentation is purely additive: enums that never call this are unaffected, and
values omitted from the map keep the zero Presentation. Calling it more than
once for the same enum merges, with later entries winning for the same key, so
it is safe to attach colors and art from different places.

Will error if the set has been finished, if no enum in this set has that name,
or if any key in the map is not a valid value for that enum.

	var climateEnum = enums.MustAdd("climate", map[enum.EnumKey]string{...})

	func init() {
		enums.MustSetPresentation("climate", map[enum.EnumKey]enum.Presentation{
			climateArid:    {CSSColor: "#d9a441", Art: "img/climate/arid.png"},
			climateHumid:   {CSSColor: "#3f8f5b", Art: "img/climate/humid.png"},
		})
	}
*/
func (e *Set) SetPresentation(enumName string, presentation map[EnumKey]Presentation) error {

	if e.finished.Load() {
		return errors.New("the set has been finished so presentation can no longer be set")
	}

	theEnum, ok := e.enums[enumName].(*enum)

	if !ok || theEnum == nil {
		return errors.New("no enum in this set named " + enumName)
	}

	for key := range presentation {
		if !theEnum.Valid(key) {
			return errors.New(strconv.Itoa(int(key)) + " is not a valid value for enum " + enumName)
		}
	}

	if theEnum.presentation == nil {
		theEnum.presentation = make(map[EnumKey]Presentation, len(presentation))
	}

	for key, value := range presentation {
		theEnum.presentation[key] = value
	}

	return nil
}

// MustSetPresentation is like SetPresentation, but instead of an error it will
// panic if the presentation cannot be set. This is useful for attaching
// presentation at package-level initialization, where any failure should stop
// the program from booting at all.
func (e *Set) MustSetPresentation(enumName string, presentation map[EnumKey]Presentation) {
	if err := e.SetPresentation(enumName, presentation); err != nil {
		panic("Couldn't set presentation on enum set: " + err.Error())
	}
}

// MustCombine is like Combine, but if it would have errored it will panic.
// Suitable for usage at package-level initalization, where any panics will be
// found during initialization.
func (e *Set) MustCombine(name string, enums ...Enum) Enum {
	result, err := e.Combine(name, enums...)

	if err != nil {
		panic("Couldn't combine sets: " + err.Error())
	}

	return result
}

// Combine creates a new enum that is the combination of the enumerated enums.
// The enums need not be in this set. Will error if the combined enum is invalid
// (e.g. overlapping index or strings)
func (e *Set) Combine(name string, enums ...Enum) (Enum, error) {
	values := make(map[EnumKey]string)
	for _, en := range enums {
		for _, n := range en.Values() {
			if _, ok := values[n]; ok {
				return nil, errors.New(strconv.Itoa(int(n)) + " (" + en.String(n) + ") from enum named " + en.Name() + " was already in the set from another enum")
			}
			values[n] = en.String(n)
		}
	}
	result, err := e.addEnumImpl(name, values)
	if err != nil {
		return nil, err
	}
	//Carry presentation across, so combining enums doesn't silently drop the
	//display data the constituent enums declared.
	for _, en := range enums {
		if !en.HasPresentation() {
			continue
		}
		for _, n := range en.Values() {
			if p := en.Presentation(n); !p.Zero() {
				if result.presentation == nil {
					result.presentation = make(map[EnumKey]Presentation)
				}
				result.presentation[n] = p
			}
		}
	}
	return result, nil
}

/*
Add ads an enum with the given name and values to the enum manager. Will error
if that name has already been added or if the config you provide has more than
one string with the same value.
*/
func (e *Set) Add(enumName string, values map[EnumKey]string) (Enum, error) {
	return e.addEnumImpl(enumName, values)
}

func (e *Set) addEnumImpl(enumName string, values map[EnumKey]string) (*enum, error) {
	if len(values) == 0 {
		return nil, errors.New("No values provided")
	}

	enum := &enum{
		name:         enumName,
		values:       make(map[EnumKey]string),
		defaultValue: IllegalValue,
		//We'll set this to the real maxValue later.
		maxValue: 0,
	}

	var maxSeenVal EnumKey
	seenValues := make(map[string]bool)

	for v, s := range values {

		normalizedS := normalizeStringKey(s)

		numString := strconv.Itoa(int(v))

		if seenValues[numString] {
			return nil, errors.New("The string value of " + numString + " was already in the enum")
		}

		if seenValues[normalizedS] {
			return nil, errors.New("String " + s + " was not unique within enum " + enumName)
		}

		if v > maxSeenVal {
			maxSeenVal = v
		}

		//We put in both values into seenValues here because it's legal for a
		//const to have its string-value be the stringification of its own
		//int.
		seenValues[numString] = true
		seenValues[normalizedS] = true

		enum.values[v] = s

		if v < enum.defaultValue {
			enum.defaultValue = v
		}

	}

	enum.maxValue = maxSeenVal

	if err := e.addEnum(enumName, enum); err != nil {
		return nil, err
	}
	return enum, nil
}

func (e *Set) addEnum(enumName string, enum Enum) error {

	if e.finished.Load() {
		return errors.New("The set has been finished so no more enums can be added")
	}

	if _, ok := e.enums[enumName]; ok {
		return errors.New("That enum name has already been provided")
	}

	e.enums[enumName] = enum

	return nil
}

func (e *enum) TreeEnum() TreeEnum {
	if e.parents != nil {
		return e
	}

	return nil
}

func (e *enum) RangeEnum() RangeEnum {
	if len(e.dimensions) > 0 {
		return e
	}
	return nil
}

// Values returns the enum's values in ascending EnumKey order. The order is
// part of the contract: clients render enums as ordered lists, and ranging over
// the underlying map instead would hand them a different order on every run.
func (e *enum) Values() []EnumKey {
	result := make([]EnumKey, len(e.values))
	counter := 0
	for key := range e.values {
		result[counter] = key
		counter++
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func (e *enum) Presentation(val EnumKey) Presentation {
	if e.presentation == nil {
		return Presentation{}
	}
	return e.presentation[val]
}

func (e *enum) HasPresentation() bool {
	for _, p := range e.presentation {
		if !p.Zero() {
			return true
		}
	}
	return false
}

func (e *enum) SubsetOf(other Enum) bool {
	//TODO: in the case where e was Combine()'d into other, if we kept track of
	//that in the Enum, we could short circuit this.
	for k, v := range e.values {
		if !other.Valid(k) {
			return false
		}
		if other.String(k) != v {
			return false
		}
	}
	return true
}

func (e *enum) DefaultValue() EnumKey {
	return e.defaultValue
}

func (e *enum) MaxValue() EnumKey {
	return e.maxValue
}

func (e *enum) RandomValue(r *rand.Rand) EnumKey {
	keys := make([]EnumKey, len(e.values))

	i := 0
	for key := range e.values {
		keys[i] = key
		i++
	}

	var index int

	if r == nil {
		index = rand.Intn(len(keys))
	} else {
		index = r.Intn(len(keys))
	}

	return keys[index]
}

func (e *enum) Valid(val EnumKey) bool {
	_, ok := e.values[val]
	return ok
}

func (e *enum) String(val EnumKey) string {
	return e.values[val]
}

func (e *enum) Name() string {
	return e.name
}

func normalizeStringKey(in string) string {
	return strings.TrimSpace(strings.ToLower(in))
}

func (e *enum) ValueFromString(in string) EnumKey {
	normalizedIn := normalizeStringKey(in)
	for v, str := range e.values {
		if normalizeStringKey(str) == normalizedIn {
			return v
		}
	}
	//Hmmm... see if they gave us the string equivalent of the int?
	num, err := strconv.Atoi(in)
	if err == nil {
		if _, ok := e.values[EnumKey(num)]; ok {
			return EnumKey(num)
		}
	}
	return IllegalValue
}

// Copy returns a copy of the Value, that is equivalent, but will not be
// locked.
func (e *variable) ImmutableCopy() ImmutableVal {
	return &variable{
		e.enum,
		e.val,
	}
}

func (e *variable) Copy() Val {
	return &variable{
		e.enum,
		e.val,
	}
}

func (e *enum) NewVal() Val {
	return e.NewRangeVal()
}

func (e *enum) MustNewVal(val EnumKey) Val {
	enu := e.NewVal()
	if err := enu.SetValue(val); err != nil {
		panic("Couldn't create mutable val: " + err.Error())
	}
	return enu
}

func (e *enum) MustNewImmutableVal(val EnumKey) ImmutableVal {
	result, err := e.NewImmutableVal(val)
	if err != nil {
		panic("Couldn't create constant: " + err.Error())
	}
	return result
}

func (e *enum) NewDefaultVal() ImmutableVal {
	c, err := e.NewImmutableVal(e.DefaultValue())
	if err != nil {
		panic("Unexpected error in NewDefaultConst: " + err.Error())
	}
	return c
}

func (e *enum) NewImmutableVal(val EnumKey) (ImmutableVal, error) {
	variable := e.NewVal()
	if err := variable.SetValue(val); err != nil {
		return nil, err
	}
	return variable, nil
}

func (e *enum) NewEnumSlice() EnumSlice {
	return &enumSlice{
		enum: e,
		vals: nil,
	}
}

func (e *enum) MarshalJSON() ([]byte, error) {
	obj := map[string]interface{}{
		"Values":       e.values,
		"DefaultValue": e.defaultValue,
	}

	if e.RangeEnum() != nil {
		obj["Dimensions"] = e.dimensions
	}

	if e.TreeEnum() != nil {
		obj["Parents"] = e.parents
	}

	return json.Marshal(obj)
}

// The enum marshals as the string value of the enum so it's more readable.
func (e *variable) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.String())
}

// UnmarshalJSON expects the blob to be the string value. Will error if that
// doesn't correspond to a valid value for this enum.
func (e *variable) UnmarshalJSON(blob []byte) error {
	var str string
	if err := json.Unmarshal(blob, &str); err != nil {
		return err
	}
	val := e.enum.ValueFromString(str)
	if val == IllegalValue {
		return errors.New("That string value had no enum in the value")
	}
	return e.SetValue(val)
}

func (e *variable) Enum() Enum {
	return e.enum
}

func (e *variable) Value() EnumKey {
	return e.val
}

func (e *variable) String() string {
	return e.enum.String(e.val)
}

func (e *variable) SetValue(val EnumKey) error {
	if !e.enum.Valid(val) {
		return errors.New("That value is not valid for this enum")
	}
	e.val = val
	return nil
}

func (e *variable) SetStringValue(str string) error {
	val := e.Enum().ValueFromString(str)
	return e.SetValue(val)
}

// Equals returns true if the two Consts are equivalent.
func (e *variable) Equals(other ImmutableVal) bool {
	if other == nil {
		return false
	}
	if e.Enum() != other.Enum() {
		return false
	}
	if e.Value() != other.Value() {
		return false
	}
	return true
}
