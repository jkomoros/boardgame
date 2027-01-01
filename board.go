package boardgame

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/jkomoros/boardgame/enum"
)

// ImmutableBoard is a version of a Board without any of the mutator methods.
// See Board for more.
type ImmutableBoard interface {
	// Counts returns how many components each space holds, in space order:
	// the order of Spaces, which for an enum-keyed board is the enum's
	// Values order. The result is a fresh slice the caller may modify. It is
	// the same shape MoveCountsTo accepts.
	Counts() []int
	// MayMoveCountsTo reports whether MoveCountsTo(dest, counts) would
	// succeed, without changing anything. It is designed for Legal(), so
	// that the check and the act are the same question about the same
	// vector. See Board.MoveCountsTo for the rules.
	MayMoveCountsTo(dest ImmutableBoard, counts []int) error
	ImmutableSpaces() []ImmutableStack
	ImmutableSpaceAt(index int) ImmutableStack
	// Enum returns the enum that identifies the board's spaces, or nil when
	// this board is indexed only by position.
	Enum() enum.Enum
	// ImmutableSpaceAtKey returns the space identified by key. It returns nil
	// when this board has no associated enum or key is not part of that enum.
	ImmutableSpaceAtKey(key enum.EnumKey) ImmutableStack
	Len() int
	state() *state
	setState(st *state)
}

// Board represents an array of growable Stacks. They're useful for
// representing spaces on a board, which may allow unlimited components to
// reside in them, or have a maxium number of occupants. If each board's space
// only allows a single item, it's often equivalent--and simpler--to just use a
// single Stack of a FixedSize. Get one from deck.NewBoard(). See also
// ImmutableBiard, which is the same, but without mutator methods.
type Board interface {
	ImmutableBoard
	Spaces() []Stack
	SpaceAt(index int) Stack
	// SpaceAtKey is the mutable counterpart of ImmutableSpaceAtKey.
	SpaceAtKey(key enum.EnumKey) Stack
	// MoveCountsTo moves counts[i] components from this board's i-th space
	// to dest's i-th space, for every space, as one all-or-nothing
	// transfer: if any space cannot supply or accept its count, nothing
	// moves. Within a space it behaves like Stack.MoveCountTo, moving the
	// first components in order.
	//
	// counts is in space order (see Counts); enum.Counts builds one by key.
	// Both boards must be keyed by the same enum (or both be positional)
	// and counts must have exactly one entry per space; a count may be zero
	// but not negative. Stack constraints on the destination spaces are
	// checked against the transfer as a whole, in space order, so a
	// constraint on one space sees what the earlier spaces received. An
	// error names the space that failed.
	MoveCountsTo(dest Board, counts []int) error

	applySanitizationPolicy(policy Policy)
	//Used to copy from other boards. See mutableStack.importFrom for more about how these work.
	importFrom(other ImmutableBoard) error
}

type board struct {
	spaces []*growableStack
	enum   enum.Enum
}

// NewBoard returns a new board associated with the given deck. length is the
// number of spaces to create. maxSize is the maximum size for each growable
// Stack in the board. 0 means "no limitation". If you pass maxSize of 1,
// consider simply using a sized Stack for that property instead, as those are
// semantically equivalent, and a sized Stack is simpler. Typically you'd use
// this in your GameDelegate's GameStateConstructor() and other similar
// methods; although in practice it is much more common to use struct-tag based
// inflation, making direct use of this constructor unnecessary. See
// StructInflater for more.
func (d *Deck) NewBoard(length int, maxSize int) Board {
	return d.newBoard(length, maxSize, nil)
}

// NewBoardForEnum returns a board with one space for each value in the enum.
// Enum keys need not be contiguous: the enum's ascending Values order defines
// the stable positional order used by Spaces and persisted state.
func (d *Deck) NewBoardForEnum(theEnum enum.Enum, maxSize int) Board {
	if theEnum == nil {
		return nil
	}
	return d.newBoard(len(theEnum.Values()), maxSize, theEnum)
}

func (d *Deck) newBoard(length int, maxSize int, theEnum enum.Enum) Board {
	if length <= 0 {
		return nil
	}

	spaces := make([]*growableStack, length)

	board := &board{enum: theEnum}

	for i := 0; i < length; i++ {
		gStack := d.NewStack(maxSize).(*growableStack)
		gStack.board = board
		gStack.boardIndex = i
		spaces[i] = gStack
	}

	board.spaces = spaces

	return board
}

func (b *board) Enum() enum.Enum {
	return b.enum
}

func (b *board) indexForKey(key enum.EnumKey) int {
	if b.enum == nil || !b.enum.Valid(key) {
		return -1
	}
	for i, candidate := range b.enum.Values() {
		if candidate == key {
			return i
		}
	}
	return -1
}

func (b *board) setState(st *state) {
	for _, stack := range b.spaces {
		stack.setState(st)
	}
}

func (b *board) state() *state {
	if len(b.spaces) < 1 {
		return nil
	}
	return b.spaces[0].state()
}

func (b *board) importFrom(other ImmutableBoard) error {

	otherB, ok := other.(*board)

	if !ok {
		return errors.New("other isn't a board")
	}

	for i, space := range b.spaces {
		if err := space.importFrom(otherB.spaces[i]); err != nil {
			return errors.New("Couldn't import, stack " + strconv.Itoa(i) + " errored: " + err.Error())
		}
	}

	return nil
}

func (b *board) ImmutableSpaces() []ImmutableStack {
	result := make([]ImmutableStack, len(b.spaces))

	for i, item := range b.spaces {
		result[i] = item
	}

	return result
}

func (b *board) ImmutableSpaceAt(index int) ImmutableStack {
	if index < 0 || index >= b.Len() {
		return nil
	}
	return b.spaces[index]
}

func (b *board) ImmutableSpaceAtKey(key enum.EnumKey) ImmutableStack {
	return b.ImmutableSpaceAt(b.indexForKey(key))
}

func (b *board) Spaces() []Stack {
	result := make([]Stack, len(b.spaces))

	for i, item := range b.spaces {
		result[i] = item
	}

	return result
}

func (b *board) SpaceAt(index int) Stack {
	if index < 0 || index >= b.Len() {
		return nil
	}
	return b.spaces[index]
}

func (b *board) SpaceAtKey(key enum.EnumKey) Stack {
	return b.SpaceAt(b.indexForKey(key))
}

func (b *board) Len() int {
	return len(b.spaces)
}

type boardJSONObj struct {
	Spaces []json.RawMessage
	Enum   string   `json:",omitempty"`
	Keys   []string `json:",omitempty"`
}

func (b *board) MarshalJSON() ([]byte, error) {
	spaces := make([]json.RawMessage, len(b.spaces))
	for i, space := range b.spaces {
		blob, err := json.Marshal(space)
		if err != nil {
			return nil, err
		}
		spaces[i] = blob
	}

	obj := &boardJSONObj{
		Spaces: spaces,
	}
	if b.enum != nil {
		obj.Enum = b.enum.Name()
		for _, key := range b.enum.Values() {
			obj.Keys = append(obj.Keys, b.enum.String(key))
		}
	}

	return json.Marshal(obj)

}

func (b *board) UnmarshalJSON(blob []byte) error {
	obj := &boardJSONObj{}

	if err := json.Unmarshal(blob, obj); err != nil {
		return err
	}
	if len(obj.Spaces) != len(b.spaces) {
		return errors.New("board has " + strconv.Itoa(len(obj.Spaces)) + " persisted spaces, want " + strconv.Itoa(len(b.spaces)))
	}
	if obj.Enum != "" && (b.enum == nil || obj.Enum != b.enum.Name()) {
		return errors.New("board persisted enum " + strconv.Quote(obj.Enum) + " does not match configured board enum")
	}

	if obj.Enum != "" || obj.Keys != nil {
		if b.enum == nil || len(obj.Keys) != len(b.spaces) {
			return errors.New("board persisted keys do not match configured board enum")
		}
		for index, key := range b.enum.Values() {
			if obj.Keys[index] != b.enum.String(key) {
				return errors.New("board persisted key order does not match configured board enum")
			}
		}
	}

	for i, blob := range obj.Spaces {
		if err := b.spaces[i].UnmarshalJSON(blob); err != nil {
			return err
		}
	}

	return nil
}

func (b *board) Counts() []int {
	result := make([]int, len(b.spaces))
	for i, space := range b.spaces {
		result[i] = space.NumComponents()
	}
	return result
}

// BoardSpaceError is the error a counted transfer between boards
// (Board.MoveCountsTo, ImmutableBoard.MayMoveCountsTo) returns when one
// particular space is the reason it cannot happen. Use errors.As to find out
// which, for example to tell a player which resource they are short of.
type BoardSpaceError struct {
	// Space names the space: its enum key's string on an enum-keyed board,
	// "space N" on a positional one.
	Space string
	// Index is the space's position in the board.
	Index int
	// Err is why that space's part of the transfer is not allowed.
	Err error
}

func (e *BoardSpaceError) Error() string { return e.Space + ": " + e.Err.Error() }

// Unwrap returns the underlying reason.
func (e *BoardSpaceError) Unwrap() error { return e.Err }

func (b *board) spaceError(index int, err error) error {
	return &BoardSpaceError{Space: b.spaceLabel(index), Index: index, Err: err}
}

// spaceLabel names a space for errors: its enum key's string, or its index
// on a positional board.
func (b *board) spaceLabel(index int) string {
	if b.enum != nil {
		return b.enum.String(b.enum.Values()[index])
	}
	return "space " + strconv.Itoa(index)
}

// prepareBoardCountsTransfer validates everything about a counted board
// transfer that cannot change while it runs, and returns one plan per space
// that moves at least one component.
func prepareBoardCountsTransfer(from ImmutableBoard, dest ImmutableBoard, counts []int) (*board, []*componentTransferPlan, error) {
	src, ok := from.(*board)
	if !ok || src == nil {
		return nil, nil, errors.New("source is not a board")
	}
	dst, ok := dest.(*board)
	if !ok || dst == nil {
		return nil, nil, errors.New("destination is not a board")
	}
	if src == dst {
		return nil, nil, errors.New("source and destination are the same board")
	}
	if src.enum != dst.enum {
		return nil, nil, errors.New("source and destination boards are not keyed by the same enum")
	}
	if len(src.spaces) != len(dst.spaces) {
		return nil, nil, errors.New("source board has " + strconv.Itoa(len(src.spaces)) + " spaces but destination has " + strconv.Itoa(len(dst.spaces)))
	}
	if len(counts) != len(src.spaces) {
		return nil, nil, errors.New("counts has " + strconv.Itoa(len(counts)) + " entries but the boards have " + strconv.Itoa(len(src.spaces)) + " spaces")
	}
	// What is wrong with the boards as a whole (different states, a state
	// that does not allow modifications, different decks) is the same for
	// every space, so report it once and blame no space for it.
	if _, err := validateComponentTransferEndpoints(src.spaces[0], dst.spaces[0]); err != nil {
		return nil, nil, err
	}
	var plans []*componentTransferPlan
	for i, count := range counts {
		plan, err := prepareComponentTransfer(src.spaces[i], dst.spaces[i], count, "")
		if err != nil {
			return nil, nil, src.spaceError(i, err)
		}
		plan.operation = "MoveCountsTo"
		plan.space = i
		if count > 0 {
			plans = append(plans, plan)
		}
	}
	return src, plans, nil
}

// validateBoardCountsTransfer checks the per-component rules of every plan.
// Like validateComponentTransferPlan it simulates on a whole-state copy when
// a constraint's verdict could depend on an earlier insertion of the same
// transfer -- but here "earlier" spans spaces, because a constraint receives
// the whole state and may look at the board's other spaces. So the gate is
// the transfer's total, never one space's count.
func validateBoardCountsTransfer(src *board, plans []*componentTransferPlan) error {
	total := 0
	constrained := false
	for _, plan := range plans {
		total += plan.count
		if stackHasConstraints(plan.destination) {
			constrained = true
		}
	}
	if total <= 1 || !constrained {
		for _, plan := range plans {
			if err := validateLiveComponentTransferPlan(plan); err != nil {
				return src.spaceError(plan.space, err)
			}
		}
		return nil
	}

	origState := plans[0].source.state()
	copiedState, err := origState.copy(false)
	if err != nil {
		return errors.New("failed to copy state for simulation: " + err.Error())
	}
	for _, plan := range plans {
		copiedFrom, err := findCorrespondingStack(plan.source, origState, copiedState)
		if err != nil {
			return errors.New("failed to find corresponding source stack: " + err.Error())
		}
		copiedDest, err := findCorrespondingStack(plan.destination, origState, copiedState)
		if err != nil {
			return errors.New("failed to find corresponding destination stack: " + err.Error())
		}
		if err := moveComponentsToChecked(copiedFrom, copiedDest, plan.count); err != nil {
			return src.spaceError(plan.space, err)
		}
	}
	return nil
}

func (b *board) MayMoveCountsTo(dest ImmutableBoard, counts []int) error {
	src, plans, err := prepareBoardCountsTransfer(b, dest, counts)
	if err != nil {
		return err
	}
	return validateBoardCountsTransfer(src, plans)
}

func (b *board) MoveCountsTo(dest Board, counts []int) error {
	src, plans, err := prepareBoardCountsTransfer(b, dest, counts)
	if err != nil {
		return err
	}
	if err := validateBoardCountsTransfer(src, plans); err != nil {
		return err
	}
	for _, plan := range plans {
		commitComponentTransferPlan(plan)
	}
	return nil
}
