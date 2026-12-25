package boardgame

import (
	stderrors "errors"
	"fmt"
)

// StoredRevisionDelegate is an optional capability for a GameDelegate whose
// persisted shape (the stored state envelope and stored move records) has a
// revision. It is the first half of the stored-revision design for issue #184:
// today it only declares which revision this binary understands, so that a
// binary refuses to load stored games written at a revision it does not know
// instead of silently misreading them. A later release extends it with the
// hooks that upgrade older stored data.
//
// A delegate that does not implement this interface has stored revision 0,
// which is also what every record written before revisions existed carries.
//
// Nothing stamps a non-zero revision on stored data yet, and no migrations
// exist: a stored record must be at exactly the delegate's revision to load.
// So a delegate that returns a non-zero revision cannot yet reload what it
// saves. Do not return non-zero in a deployed game until the release that
// adds stamping and migrations.
//
// "Stored revision" is deliberately not called a schema version, which
// already names several unrelated wire formats in this repository.
type StoredRevisionDelegate interface {
	// StoredRevision is the revision of persisted data this binary reads and
	// writes. It must be constant for the life of the process and must not be
	// negative. Zero means the persisted shape has never changed.
	StoredRevision() int
}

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
	// ErrStoredRevisionNoMigration is matched (via errors.Is) by a
	// StoredRevisionError for a record written at a lower revision than this
	// binary's, which this binary has no migration to upgrade.
	ErrStoredRevisionNoMigration = stderrors.New("no migration available for older stored record")
	// ErrStoredRevisionInvalid is matched (via errors.Is) by a
	// StoredRevisionError for a record whose revision cannot be valid: a
	// negative one, or a timer's embedded move that disagrees with the
	// envelope it is stored in.
	ErrStoredRevisionInvalid = stderrors.New("stored record has an invalid revision")
)

// StoredRevisionError is returned when a stored state or move cannot be
// loaded because of its stored revision. Use errors.As to get the details and
// errors.Is with ErrStoredRevisionNewer, ErrStoredRevisionNoMigration or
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
	// Reason is one of ErrStoredRevisionNewer, ErrStoredRevisionNoMigration
	// or ErrStoredRevisionInvalid.
	Reason error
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
	case ErrStoredRevisionNoMigration:
		explanation = "no migration is available to upgrade it"
	default:
		explanation = "that stored revision is not valid"
	}
	return fmt.Sprintf("cannot load stored %s for game type %s, game %s, version %d: stored revision %d, this binary reads revision %d: %s",
		e.Kind, e.GameType, gameID, e.Version, e.StoredRevision, e.BinaryRevision, explanation)
}

// Unwrap returns the Reason, so that errors.Is matches the sentinel errors.
func (e *StoredRevisionError) Unwrap() error {
	return e.Reason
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

// checkStoredRevision is the single guard every reader of stored state and
// move records goes through. It returns nil only when the record is at exactly
// the revision this binary reads. gameID may be empty if not known.
func (g *GameManager) checkStoredRevision(kind StoredRecordKind, gameID string, version, stored int) error {
	binary := g.storedRevision()
	if stored == binary && stored >= 0 {
		return nil
	}
	result := &StoredRevisionError{
		GameType:       g.delegate.Name(),
		GameID:         gameID,
		Version:        version,
		Kind:           kind,
		StoredRevision: stored,
		BinaryRevision: binary,
	}
	switch {
	case stored < 0:
		result.Reason = ErrStoredRevisionInvalid
	case stored > binary:
		result.Reason = ErrStoredRevisionNewer
	default:
		// The release that adds migrations replaces this branch: it will
		// upgrade the record one revision at a time instead of refusing it.
		result.Reason = ErrStoredRevisionNoMigration
	}
	return result
}

// stampStoredRevisionGameID fills in the game ID on a StoredRevisionError that
// was created where the game was not known.
func stampStoredRevisionGameID(err error, gameID string) {
	var revisionErr *StoredRevisionError
	if stderrors.As(err, &revisionErr) && revisionErr.GameID == "" {
		revisionErr.GameID = gameID
	}
}
