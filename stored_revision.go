package boardgame

import (
	"encoding/json"
	stderrors "errors"
	"fmt"

	"github.com/jkomoros/boardgame/enum"
)

// StoredRevisionDelegate is the declaring half of StoredRevisions: the stored
// revision this binary reads and writes. On its own it is only enough for a
// delegate at revision 0; a delegate that returns a non-zero revision must
// implement all of StoredRevisions, or NewGameManager fails.
//
// A delegate that does not implement this interface has stored revision 0,
// which is also what every record written before revisions existed carries.
//
// "Stored revision" is deliberately not called a schema version, which
// already names several unrelated wire formats in this repository.
type StoredRevisionDelegate interface {
	// StoredRevision is the revision of persisted data this binary reads and
	// writes. It must be constant for the life of the process and must not be
	// negative. Zero means the persisted shape has never changed.
	StoredRevision() int
}

// StoredRevisions is an optional capability for a GameDelegate whose persisted
// shape (the stored state and stored moves) has changed over time. Implement
// it when you rename, add, remove or re-encode a property of your game state,
// player state, dynamic component values or a move, or rename a move, and
// games stored before the change must keep loading.
//
// Each time the persisted shape changes, add one to what StoredRevision
// returns and teach MigrateState and MigrateMove the step from the previous
// revision. Everything this binary stores is stamped with StoredRevision. On
// every load, a record stamped with an older revision is upgraded one step at
// a time, in memory, before it is decoded into your current structs, so game
// logic only ever sees the current shape. A record stamped with a newer
// revision than the binary's is refused.
//
// Stored rows are never rewritten. A live game converges because its next
// move is stored at the current revision; a finished game is migrated again on
// every read. So every step has to stay in the delegate for as long as games
// stored at that revision may still be read, and a mistake in a step is
// repaired by fixing the step.
//
// Migrations must be pure functions of their arguments: the same stored record
// is migrated on every read, by any goroutine, and must always come out the
// same. They are handed private copies, and must not keep them.
//
// A migration works on the stored JSON of the properties you own and passes
// through whatever it does not mention. It can touch only those. Not yet
// supported, because they need changes to encodings the engine owns:
//
//   - Adding, removing or reordering the components of a deck: stacks and
//     boards store deck indexes.
//   - Reordering or renumbering an enum whose value is stored as a number,
//     including the phase enum, which every stored move records.
//   - Renaming or removing a property that holds a Timer which is active in
//     a stored game: that load fails rather than lose the timer.
//
// Moves are never replayed: migrations make old data readable, not old moves
// legal under new rules.
type StoredRevisions interface {
	StoredRevisionDelegate
	// MigrateState upgrades one stored state from revision from to from+1,
	// by modifying raw in place. It is called once per step, in order. It
	// should return an error for a from it does not know.
	MigrateState(from int, raw *RawState) error
	// MigrateMove upgrades one stored move from revision from to from+1, by
	// modifying move in place. It may rename the move. It is called for every
	// stored move, of every type, including the completion moves of durable
	// timers; leave the ones a step does not concern untouched.
	MigrateMove(from int, move *RawMove) error
}

// RawProperties is the stored JSON of one object's properties, keyed by
// property name: one game state, player state, dynamic component values or
// move. A migration renames, adds, removes and rewrites keys. The encoding of
// a value of an engine type (a stack, board, enum, timer and so on) belongs
// to the engine: move such a value between keys whole, but do not rewrite it.
type RawProperties map[string]json.RawMessage

// RawBoardFromStacks assembles the stored value of a Board property from the
// stored values of the stacks that become its spaces, in board order. It is
// for a migration that gathers separate Stack properties into one Board:
//
//	board, err := boardgame.RawBoardFromStacks(raw.Game["PileA"], raw.Game["PileB"])
//	if err != nil {
//		return err
//	}
//	raw.Game["Piles"] = board
//	delete(raw.Game, "PileA")
//	delete(raw.Game, "PileB")
//
// It is the first of the engine-owned migration helpers: the encoding of a
// board is the engine's, so a migration asks for one rather than writing it.
//
// Every value must be the stored value of a Stack property (growable, with or
// without a maximum size), all of the same deck. The stored value of a
// SizedStack is refused: a board's spaces are growable stacks, and a sized
// stack's empty slots have no meaning in one. There must be exactly as many
// stacks as the Board property has spaces, or the migrated state will not
// load.
//
// The result is positional, and carries no enum keys. A Board declared with an
// enum takes its spaces in the order of the enum's values, the same order
// SpaceAt uses, and records its keys the next time the game is stored.
func RawBoardFromStacks(stacks ...json.RawMessage) (json.RawMessage, error) {
	if len(stacks) == 0 {
		return nil, stderrors.New("a board needs at least one stack")
	}
	spaces := make([]json.RawMessage, len(stacks))
	deck := ""
	for i, stack := range stacks {
		if len(stack) == 0 {
			return nil, fmt.Errorf("stack %d has no stored value", i)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(stack, &fields); err != nil || fields == nil {
			return nil, fmt.Errorf("stack %d is not the stored value of a stack", i)
		}
		if _, ok := fields["Indexes"]; !ok {
			return nil, fmt.Errorf("stack %d is not the stored value of a stack", i)
		}
		var decoded stackJSONObj
		if err := json.Unmarshal(stack, &decoded); err != nil {
			return nil, fmt.Errorf("stack %d is not the stored value of a stack: %w", i, err)
		}
		if decoded.Deck == "" {
			return nil, fmt.Errorf("stack %d is not the stored value of a stack: it names no deck", i)
		}
		if decoded.Size != 0 {
			return nil, fmt.Errorf("stack %d is the stored value of a SizedStack, which cannot be a board space", i)
		}
		if i == 0 {
			deck = decoded.Deck
		} else if decoded.Deck != deck {
			return nil, fmt.Errorf("stack %d is of deck %q but stack 0 is of deck %q", i, decoded.Deck, deck)
		}
		spaces[i] = append(json.RawMessage(nil), stack...)
	}
	return json.Marshal(&boardJSONObj{Spaces: spaces})
}

// RawState is the game-owned part of one stored state, handed to
// StoredRevisions.MigrateState. Nothing else in the stored state is exposed.
type RawState struct {
	// Game is the stored game state.
	Game RawProperties
	// Players is the stored state of each player, by player index. A
	// migration must not change how many there are.
	Players []RawProperties
	// Components is the stored dynamic values of each component of each deck
	// that has them, by deck name and then by index in the deck. A migration
	// must not change which decks are present or how many values each has.
	Components map[string][]RawProperties

	version    int
	numPlayers int
}

// Version is the version of the stored state being migrated.
func (r *RawState) Version() int { return r.version }

// NumPlayers is the number of players in the game the state belongs to.
func (r *RawState) NumPlayers() int { return r.numPlayers }

// RawMove is one stored move, handed to StoredRevisions.MigrateMove.
type RawMove struct {
	// Name is the name of the move's type. Set it to rename the move.
	Name string
	// Properties is the stored JSON of the move's own properties.
	Properties RawProperties

	version  int
	phase    enum.EnumKey
	proposer PlayerIndex
}

// Version is the version of the game state the move produced. For the
// completion move of a durable timer that has not fired, it is the version of
// the state the timer is stored in.
func (r *RawMove) Version() int { return r.version }

// Phase is the value of the phase enum the game was in before the move was
// applied, as it was stored.
func (r *RawMove) Phase() enum.EnumKey { return r.phase }

// Proposer is the player index that proposed the move.
func (r *RawMove) Proposer() PlayerIndex { return r.proposer }

// StoredRecordKind names which kind of stored record a StoredRevisionError is
// about.
type StoredRecordKind string

const (
	// StoredRecordState is a stored state envelope.
	StoredRecordState StoredRecordKind = "state"
	// StoredRecordMove is a stored move record.
	StoredRecordMove StoredRecordKind = "move"
	// StoredRecordTimerMove is the completion move embedded in a durable
	// timer inside a stored state envelope. It has no revision of its own:
	// it inherits its envelope's.
	StoredRecordTimerMove StoredRecordKind = "timer move"
)

var (
	// ErrStoredRevisionNewer is matched (via errors.Is) by a
	// StoredRevisionError for a record written at a higher revision than this
	// binary understands. The fix is to run a newer binary.
	ErrStoredRevisionNewer = stderrors.New("stored record is newer than this binary")
	// ErrStoredRevisionMigrationFailed is matched (via errors.Is) by a
	// StoredRevisionError for a record written at a lower revision than this
	// binary's whose upgrade failed. The error names the failing step and
	// wraps what the delegate's migration returned.
	ErrStoredRevisionMigrationFailed = stderrors.New("migrating older stored record failed")
	// ErrStoredRevisionInvalid is matched (via errors.Is) by a
	// StoredRevisionError for a record whose revision cannot be valid: a
	// negative one, or a timer's embedded move that disagrees with the
	// envelope it is stored in.
	ErrStoredRevisionInvalid = stderrors.New("stored record has an invalid revision")
)

// StoredRevisionError is returned when a stored state or move cannot be
// loaded because of its stored revision. Use errors.As to get the details and
// errors.Is with ErrStoredRevisionNewer, ErrStoredRevisionMigrationFailed or
// ErrStoredRevisionInvalid to tell the cases apart.
type StoredRevisionError struct {
	// GameType is the name of the game type, from the delegate.
	GameType string
	// GameID is the ID of the game the record belongs to. It is empty when
	// the record was loaded without a game.
	GameID string
	// Version is the state version the record is for.
	Version int
	// Kind is which kind of stored record was refused.
	Kind StoredRecordKind
	// StoredRevision is the revision the record was written at.
	StoredRevision int
	// BinaryRevision is the revision this binary's delegate declares.
	BinaryRevision int
	// Reason is one of ErrStoredRevisionNewer,
	// ErrStoredRevisionMigrationFailed or ErrStoredRevisionInvalid.
	Reason error
	// StepFrom and StepTo are the migration step that failed, when Reason is
	// ErrStoredRevisionMigrationFailed: the record was being upgraded from
	// revision StepFrom to StepTo.
	StepFrom, StepTo int
	// Err is what the failing migration step returned, when Reason is
	// ErrStoredRevisionMigrationFailed. errors.Is and errors.As see it.
	Err error
}

func (e *StoredRevisionError) Error() string {
	gameID := e.GameID
	if gameID == "" {
		gameID = "(unknown)"
	}
	var explanation string
	switch e.Reason {
	case ErrStoredRevisionNewer:
		explanation = "it was written by a newer binary; run a binary at least that new"
	case ErrStoredRevisionMigrationFailed:
		explanation = fmt.Sprintf("migrating it from revision %d to %d failed: %v", e.StepFrom, e.StepTo, e.Err)
	default:
		explanation = "that stored revision is not valid"
		if e.Err != nil {
			explanation = fmt.Sprintf("it could not be read for migration: %v", e.Err)
		}
	}
	return fmt.Sprintf("cannot load stored %s for game type %s, game %s, version %d: stored revision %d, this binary reads revision %d: %s",
		e.Kind, e.GameType, gameID, e.Version, e.StoredRevision, e.BinaryRevision, explanation)
}

// Unwrap returns the Reason, so that errors.Is matches the sentinel errors,
// and the error a failing migration step returned, if any.
func (e *StoredRevisionError) Unwrap() []error {
	if e.Err == nil {
		return []error{e.Reason}
	}
	return []error{e.Reason, e.Err}
}

// storedRevisionOf returns the stored revision a delegate declares, or 0 if it
// does not implement StoredRevisionDelegate.
func storedRevisionOf(delegate GameDelegate) int {
	if revisions, ok := delegate.(StoredRevisionDelegate); ok {
		return revisions.StoredRevision()
	}
	return 0
}

// storedRevision is the stored revision this manager's delegate declares.
func (g *GameManager) storedRevision() int {
	return storedRevisionOf(g.delegate)
}

// validStoredRevisions checks, when a manager is created, that a delegate
// which declares a stored revision can also migrate up to it.
func validStoredRevisions(delegate GameDelegate) error {
	revision := storedRevisionOf(delegate)
	if revision < 0 {
		return stderrors.New("the delegate's StoredRevision must not be negative")
	}
	if _, ok := delegate.(StoredRevisions); !ok && revision > 0 {
		return fmt.Errorf("the delegate declares StoredRevision %d but does not implement StoredRevisions (MigrateState and MigrateMove), so it could not load games stored at an earlier revision", revision)
	}
	return nil
}

// storedRevisionError starts the error for a stored record that cannot be
// loaded.
func (g *GameManager) storedRevisionError(kind StoredRecordKind, gameID string, version, stored int, reason error) *StoredRevisionError {
	return &StoredRevisionError{
		GameType:       g.delegate.Name(),
		GameID:         gameID,
		Version:        version,
		Kind:           kind,
		StoredRevision: stored,
		BinaryRevision: g.storedRevision(),
		Reason:         reason,
	}
}

// checkStoredRevision is the guard every reader of stored state and move
// records goes through first. It reports whether the record is older than
// this binary and so has to be migrated, and refuses one that is newer or
// invalid. gameID may be empty if not known.
func (g *GameManager) checkStoredRevision(kind StoredRecordKind, gameID string, version, stored int) (needsMigration bool, err error) {
	binary := g.storedRevision()
	switch {
	case stored < 0:
		return false, g.storedRevisionError(kind, gameID, version, stored, ErrStoredRevisionInvalid)
	case stored > binary:
		return false, g.storedRevisionError(kind, gameID, version, stored, ErrStoredRevisionNewer)
	}
	return stored < binary, nil
}

// runMigrationSteps upgrades one record from stored to this binary's
// revision, one step at a time. step runs the delegate's hook and then checks
// what it left behind. A step that returns an error or panics stops the
// migration, and the error names it.
func (g *GameManager) runMigrationSteps(kind StoredRecordKind, gameID string, version, stored int, step func(migrations StoredRevisions, from int) error) error {
	fail := func(from int, err error) error {
		result := g.storedRevisionError(kind, gameID, version, stored, ErrStoredRevisionMigrationFailed)
		result.StepFrom, result.StepTo, result.Err = from, from+1, err
		return result
	}
	migrations, ok := g.delegate.(StoredRevisions)
	if !ok {
		return fail(stored, stderrors.New("the delegate does not implement StoredRevisions"))
	}
	for from := stored; from < g.storedRevision(); from++ {
		if err := runMigrationStep(migrations, from, step); err != nil {
			return fail(from, err)
		}
	}
	return nil
}

// runMigrationStep runs one step, turning a panic in the delegate's hook into
// an error: a stored record the hook cannot handle must fail that load, not
// the process.
func runMigrationStep(migrations StoredRevisions, from int, step func(migrations StoredRevisions, from int) error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("migration panicked: %v", recovered)
		}
	}()
	return step(migrations, from)
}

// decodeRawProperties decodes the stored JSON of one object into a private
// RawProperties.
func decodeRawProperties(blob json.RawMessage, what string) (RawProperties, error) {
	result := RawProperties{}
	if len(blob) == 0 {
		return result, nil
	}
	if err := json.Unmarshal(blob, &result); err != nil {
		return nil, fmt.Errorf("stored %s is not a JSON object: %w", what, err)
	}
	if result == nil {
		result = RawProperties{}
	}
	return result, nil
}

// migrateStoredState upgrades a decoded state envelope that is older than
// this binary to its revision, in place: the game-owned properties through
// the delegate's MigrateState, and the completion moves of its durable timers
// through MigrateMove. The envelope must already have passed
// checkStoredRevision.
func (g *GameManager) migrateStoredState(refried *refriedState, version int) error {
	stored := refried.Revision
	raw := &RawState{
		Players:    make([]RawProperties, len(refried.Players)),
		Components: make(map[string][]RawProperties, len(refried.Components)),
		version:    version,
		numPlayers: len(refried.Players),
	}
	var err error
	if raw.Game, err = decodeRawProperties(refried.Game, "game state"); err != nil {
		return err
	}
	for i, blob := range refried.Players {
		if raw.Players[i], err = decodeRawProperties(blob, fmt.Sprintf("player state %d", i)); err != nil {
			return err
		}
	}
	componentCounts := make(map[string]int, len(refried.Components))
	for deck, values := range refried.Components {
		componentCounts[deck] = len(values)
		raw.Components[deck] = make([]RawProperties, len(values))
		for i, blob := range values {
			if raw.Components[deck][i], err = decodeRawProperties(blob, fmt.Sprintf("component values %s %d", deck, i)); err != nil {
				return err
			}
		}
	}

	err = g.runMigrationSteps(StoredRecordState, "", version, stored, func(migrations StoredRevisions, from int) error {
		if err := migrations.MigrateState(from, raw); err != nil {
			return err
		}
		// What is not a game-owned property is not the migration's to
		// change: the engine's own records are indexed by these.
		if raw.Game == nil {
			return stderrors.New("MigrateState removed the game state")
		}
		if len(raw.Players) != raw.numPlayers {
			return fmt.Errorf("MigrateState changed the number of players from %d to %d", raw.numPlayers, len(raw.Players))
		}
		for i, player := range raw.Players {
			if player == nil {
				return fmt.Errorf("MigrateState removed player state %d", i)
			}
		}
		if len(raw.Components) != len(componentCounts) {
			return stderrors.New("MigrateState changed which decks have component values, which is not supported")
		}
		for deck, count := range componentCounts {
			values, ok := raw.Components[deck]
			if !ok || len(values) != count {
				return fmt.Errorf("MigrateState changed the component values of deck %s, which is not supported", deck)
			}
			for i, value := range values {
				if value == nil {
					return fmt.Errorf("MigrateState removed component values %s %d", deck, i)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if refried.Game, err = json.Marshal(raw.Game); err != nil {
		return err
	}
	for i, player := range raw.Players {
		if refried.Players[i], err = json.Marshal(player); err != nil {
			return err
		}
	}
	for deck, values := range raw.Components {
		for i, value := range values {
			if refried.Components[deck][i], err = json.Marshal(value); err != nil {
				return err
			}
		}
	}

	// A durable timer's completion move inherits the revision of the
	// envelope it is stored in, so it is migrated along with it.
	for i := range refried.Timers {
		move := refried.Timers[i].Move
		if move == nil {
			continue
		}
		embedded := *move
		embedded.Version = version
		migrated, err := g.migratedMoveRecord(StoredRecordTimerMove, "", &embedded)
		if err != nil {
			return err
		}
		migrated.Version = move.Version
		refried.Timers[i].Move = migrated
	}
	refried.Revision = g.storedRevision()
	return nil
}

// migratedMoveRecord returns record as this binary reads it: record itself
// if it is already at this binary's revision, or an upgraded copy if it is
// older. record is never modified, so a record a storage layer or cache still
// holds stays exactly as it was stored. A record newer than this binary, or
// invalid, is refused. gameID may be empty if not known.
func (g *GameManager) migratedMoveRecord(kind StoredRecordKind, gameID string, record *MoveStorageRecord) (*MoveStorageRecord, error) {
	needsMigration, err := g.checkStoredRevision(kind, gameID, record.Version, record.Revision)
	if err != nil {
		return nil, err
	}
	if !needsMigration {
		return record, nil
	}
	fail := func(err error) error {
		result := g.storedRevisionError(kind, gameID, record.Version, record.Revision, ErrStoredRevisionInvalid)
		result.Err = err
		return result
	}
	properties, err := decodeRawProperties(record.Blob, "move")
	if err != nil {
		return nil, fail(err)
	}
	raw := &RawMove{
		Name: record.Name, Properties: properties,
		version: record.Version, phase: record.Phase, proposer: record.Proposer,
	}
	err = g.runMigrationSteps(kind, gameID, record.Version, record.Revision, func(migrations StoredRevisions, from int) error {
		if err := migrations.MigrateMove(from, raw); err != nil {
			return err
		}
		if raw.Name == "" {
			return stderrors.New("MigrateMove left the move without a name")
		}
		if raw.Properties == nil {
			return stderrors.New("MigrateMove removed the move's properties")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	result := *record
	result.Name = raw.Name
	if result.Blob, err = json.Marshal(raw.Properties); err != nil {
		return nil, fail(err)
	}
	result.Revision = g.storedRevision()
	return &result, nil
}

// stampStoredRevisionGameID fills in the game ID on a StoredRevisionError that
// was created where the game was not known.
func stampStoredRevisionGameID(err error, gameID string) {
	var revisionErr *StoredRevisionError
	if stderrors.As(err, &revisionErr) && revisionErr.GameID == "" {
		revisionErr.GameID = gameID
	}
}
