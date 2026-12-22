package boardgame

import (
	"fmt"
	"sort"

	"github.com/jkomoros/boardgame/enum"
)

// LegalContext is the entire vocabulary a LegalPredicate's Evaluate func may
// reference — the wall before the Turing tarpit: no I/O, no mutation,
// nothing beyond these four fields. See the design spec §1 "Predicates are
// structs-with-a-func, not interfaces".
type LegalContext struct {
	// State is the state being evaluated against.
	State ImmutableState
	// Move is the move being evaluated. It is nil for every predicate whose
	// declared Reads include no move-dependent path (move.X,
	// players[move.F].X, or a [move.F] board selector): the engine withholds
	// the move so a field-independent predicate's memoized verdict can never
	// depend on it (legal_reads.go). Prefer ctx.ResolvePath over reaching
	// into Move directly.
	Move Move
	// ProposerPlayerIndex is the runtime PlayerIndex proposing the move. It is
	// a concrete player during ordinary play and AdminPlayerIndex for engine
	// actions; ObserverPlayerIndex and AnyPlayerIndex are never actors.
	ProposerPlayerIndex PlayerIndex
	// Chest is the game's component chest.
	Chest *ComponentChest
	// reads is set by evalLegalPredicate while one predicate evaluates; it
	// scopes ResolvePath to that predicate's declared Reads (legal_reads.go).
	reads *legalReadEnforcement

	// movePlayer is "the move's player" (legalMovePlayerIndex), resolved
	// once by the plan before any predicate runs, while the full move is
	// still in hand. "player.X" paths read it instead of re-deriving it, so
	// they never need ctx.Move themselves. Unset (movePlayerResolved false)
	// for a hand-built context, which resolves on demand.
	movePlayer         PlayerIndex
	movePlayerResolved bool
}

// withMovePlayer returns c with the move's player resolved and pinned. If
// resolution panics (a delegate's CurrentPlayerIndex misbehaving), c is
// returned unresolved: the predicates that read "player.X" then resolve on
// demand inside evalLegalPredicate's recover and fail closed, exactly as
// before the move's player was pinned.
func (c LegalContext) withMovePlayer() (resolved LegalContext, fromMove bool) {
	if c.movePlayerResolved || c.State == nil {
		return c, false
	}
	defer func() {
		if recover() != nil {
			resolved, fromMove = c, false
		}
	}()
	resolved = c
	resolved.movePlayer, fromMove = legalMovePlayerIndex(c.State, c.Move, c.ProposerPlayerIndex)
	resolved.movePlayerResolved = true
	return resolved, fromMove
}

// LegalPredicate is one resolved legality question: either a leaf, built by
// a LegalPredicateConstructor from a LegalSpec, or a compositor (only "any"
// in v1), whose Sub holds its children. See the design spec §1.
type LegalPredicate struct {
	// Name is the registry identity of this predicate, e.g.
	// "playerPropAtLeast", or "any" for the any-compositor.
	Name string
	// Args are the string arguments this predicate was constructed with.
	// With Name, this round-trips the registry. Empty for compositors.
	Args []string
	// Reads is the declared read-set: a conservative over-approximation of
	// the state this predicate's Evaluate depends on, used for memo
	// bucketing, client evaluability and (in the future) dirty-tracking. For
	// the "any" compositor, Reads is the union of its children's Reads.
	//
	// Reads is enforced, not trusted (legal_reads.go): Evaluate receives the
	// move only if Reads declares a move-dependent path, and ctx.ResolvePath
	// resolves only declared paths. Leave Reads nil to derive one
	// LegalFacetValues read per path-shaped Arg; set it (even to an empty,
	// non-nil slice) to declare it explicitly, e.g. for a narrower facet.
	Reads []LegalRead
	// Cost is a coarse cost tier, metadata only in v1. For "any", Cost is
	// the max of its children's Cost.
	Cost LegalCost
	// Evaluate is the pure function that computes this predicate's verdict.
	// Callers should invoke it via evalLegalPredicate rather than directly,
	// so that a zero-value (invalid) verdict, a panic, or an undeclared
	// touch of a nil ctx.Move are all converted to a fail-closed
	// LegalUnknown instead of propagating.
	Evaluate func(ctx LegalContext) LegalVerdict
	// RequiredReadTypes optionally pins the PropertyType expected at each
	// declared path. Boot validation rejects a present-but-wrongly-typed
	// property instead of allowing every runtime evaluation to become Unknown.
	RequiredReadTypes map[LegalPropPath]PropertyType
	// AllowedReadTypes is the honest polymorphic counterpart to
	// RequiredReadTypes: the property at each declared path must have one of
	// the listed types. A path may appear in exactly one of these maps. This is
	// intentionally uncommon; catalog predicates should prefer the stronger
	// single-type contract whenever their evaluator does.
	AllowedReadTypes map[LegalPropPath][]PropertyType
	// RequiredComponentFields declares static component-value fields read
	// through a stack. Boot validation checks every concrete component in the
	// stack's deck exposes the named field with one of AllowedTypes. This is a
	// deliberately narrow companion to RequiredReadTypes: it supports closed
	// component selectors without adding arbitrary property traversal to the
	// legal path grammar.
	RequiredComponentFields []LegalComponentFieldRequirement
	// AdminPolicy is copied from the originating spec. AdminBypass is legal
	// only for proposer-dependent predicates and prevents them from trying to
	// resolve AdminPlayerIndex as an ordinary player.
	AdminPolicy LegalAdminPolicy
	// UsesProposer declares that Evaluate depends on the proposing actor even
	// when that dependency is not represented by a proposer.* Read (for
	// example, comparing the proposer with a move's PlayerIndex field).
	UsesProposer bool
	// ClientEvaluable means the generic client catalog knows this predicate's
	// semantics. Serialization alone is insufficient: game-defined predicates
	// and compositors without serialized children are deliberately false.
	ClientEvaluable bool
	// EmittedTemplates is the conservative set of template keys this
	// predicate's Evaluate may emit in a Fail (or Message-carrying Unknown)
	// verdict — the effective keys AFTER any Spec.Message override was
	// applied at construction time. It is populated by the constructor that
	// built the predicate (each catalog constructor lists the key(s) its
	// Evaluate can FailT with; a game-registered constructor should do the
	// same). Boot-time validation (validateLegalEmittedTemplates) checks
	// every key here against the game's merged template table, so a
	// predicate that can emit an unregistered template key fails at
	// NewGameManager naming the owning move rather than rendering a bare key
	// mid-game — closing the spec §3 "unregistered keys are a boot error"
	// invariant for game-registered predicates and implicit catalog
	// defaults alike. Empty/nil is allowed (an opaque escape-hatch wrapper,
	// or a predicate that never fails with a template, declares none).
	EmittedTemplates []string
	// EmittedBindings maps each template key in EmittedTemplates to the set
	// of binding names Evaluate is GUARANTEED to attach whenever it emits a
	// Message with that key (footgun-batch F4). Boot-time validation
	// (validateLegalEmittedBindings) extracts the {placeholders} from each
	// key's resolved template body — including WithMessage retargets and
	// ConfigureLegalTemplates body overrides — and requires them to be a
	// subset of that key's entry here, so a template referencing a binding
	// its predicate never emits fails at NewGameManager (naming the owning
	// move, the key, and the missing binding) rather than rendering the bare
	// placeholder name mid-game. A key whose Evaluate emission carries no
	// bindings maps to nil/empty. When two distinct emission branches are
	// collapsed onto ONE key by a Spec.Message override (e.g. mayMoveTo's
	// no-component and may-not-move branches), the entry must be the
	// INTERSECTION of the branches' binding sets — only a binding present on
	// every emission with that key is guaranteed renderable. Like
	// EmittedTemplates, this is server-side construction metadata, never
	// serialized (LegalPredicate has no wire form; LegalSpec is the wire
	// shape). A nil map means "no metadata declared": validation is skipped
	// for the whole predicate. Every catalog constructor populates it;
	// game-registered constructors are strongly encouraged to (see
	// legal/doc.go's game-registered predicates section) but a nil map stays
	// legal so existing registrations keep booting.
	EmittedBindings map[string][]string
	// Sub holds child predicates; only set for compositors ("any" in v1).
	Sub []*LegalPredicate
	// opaque marks an escape-hatch wrapper predicate (e.g. LegalCustom) that
	// has no serialized form: it did not come from resolving a LegalSpec
	// and cannot be turned back into one. Unexported: only this package's
	// escape-hatch wrapper (added in a later task) sets it.
	opaque bool
	// readScope caches the enforcement view of Reads, computed at boot by
	// sealLegalPredicate (legal_reads.go).
	readScope *legalReadScope
	// residue marks a framework base type's contributed opaque check (see
	// legal_residue.go). Every residue predicate is also opaque.
	residue bool
}

// LegalComponentFieldRequirement is boot-validation metadata for a static
// component value read. StackPath must also be declared as a Values read by
// the predicate. AllowedTypes is intentionally explicit and closed. When
// RequiredEnumValue is non-nil, enum-typed fields must define that value.
type LegalComponentFieldRequirement struct {
	StackPath         LegalPropPath
	Field             string
	AllowedTypes      []PropertyType
	RequiredEnumValue *string
	// ComparableTypeGroup, when non-empty, requires every matching field in
	// every reachable deck and every requirement with the same group to have
	// one PropertyType. Pairwise scalar comparisons use this to fail at boot
	// instead of returning Unknown only for a particular component pairing.
	ComparableTypeGroup string
}

// Serializable reports whether p (and, recursively, every predicate in its
// Sub tree) has a serialized form: it is false if p itself is an opaque
// escape-hatch wrapper, or if any of its Sub predicates is not itself
// Serializable. A nil p is not Serializable.
func (p *LegalPredicate) Serializable() bool {
	if p == nil {
		return false
	}
	if p.opaque {
		return false
	}
	for _, sub := range p.Sub {
		if !sub.Serializable() {
			return false
		}
	}
	return true
}

// LegalPredicateConstructor is a named factory that turns a LegalSpec into a
// *LegalPredicate. Constructors mirror constraints.StackConstraintConstructor:
// games register their own predicates through the same registry mechanism
// resolveLegalSpecs consumes, which is how a game-specific check (e.g.
// checkers' board-geometry predicate) stays serializable. See the design
// spec §1.
type LegalPredicateConstructor struct {
	// Name is the registry key this constructor is registered under. It
	// should match the Name every LegalSpec it constructs from carries.
	Name string
	// Constructor builds a *LegalPredicate from spec. resolve is provided so
	// a constructor whose spec has its own notion of sub-specs (distinct
	// from the "any" compositor) can recursively resolve them through the
	// same registry and validation path as top-level specs.
	Constructor func(spec LegalSpec, chest *ComponentChest,
		resolve func(LegalSpec) (*LegalPredicate, error)) (*LegalPredicate, error)
	// residue marks a constructor built by NewLegalResidueConstructor: its
	// predicates are a framework base type's own opaque check. Unexported so
	// only that helper can claim it.
	residue bool
}

// legalAnyCompositorName is the registry-reserved name of the sole v1
// compositor. It is intercepted directly in resolveLegalSpecs's resolve
// closure rather than going through the registry map, so that "any" cannot
// be shadowed or omitted by a caller-supplied registry. See spec §1
// "Anti-tarpit rules": any is the only compositor in v1, enforced to depth
// 1 (no sub of an any may itself be an any), and requires at least 2 subs.
const legalAnyCompositorName = "any"

// resolveLegalSpecs resolves specs against registry, producing the
// corresponding *LegalPredicate slice in the same order. It enforces the
// anti-tarpit rules from spec §1: an unknown Name is an error naming the
// offending spec; "any" is the only compositor (any other Name with Sub set
// is not itself special-cased — Sub is only meaningful to the "any"
// resolution path and to whatever a specific constructor chooses to do with
// it via the resolve callback); an "any" is enforced to depth 1 — no "any"
// may be resolved anywhere beneath another "any" on the same resolution
// path; an "any" with fewer than 2 Sub is rejected.
//
// The depth-1 rule is enforced at RESOLUTION time, not by literally
// inspecting each sub-spec's Name: the resolve closure handed to every
// constructor (via LegalPredicateConstructor.Constructor's resolve
// parameter) closes over whether the current resolution is already inside
// an "any". A constructor that internally calls resolve on an
// {Name: "any", ...} spec — even though its own spec's Name is something
// else entirely, e.g. a game-registered "wrapsAnAny" — hits the same check
// as a spec whose Sub literally names "any" directly, because the
// enforcement lives in what gets resolved, not in what the literal spec
// tree looks like. This closes a bypass where a constructor could plant a
// depth-2 "any" by resolving one internally and returning it as its own
// predicate. See checkNoNestedAny below for a second, independent
// belt-and-suspenders check over the resulting *LegalPredicate tree, which
// also catches a constructor that hand-builds a nested-"any"
// *LegalPredicate without ever calling resolve.
//
// resolveLegalSpecs is also where every resolved predicate's declared Reads
// paths are validated via validateLegalPath, so a typo in a Read's path
// fails at boot (naming the offending predicate and path) rather than
// surfacing mid-game. Because validateLegalPath needs both an example state
// (for game.*/player.*/proposer.*/players[*].* paths) and a move reader (for move.*
// paths), resolveLegalSpecs takes both as explicit parameters, beyond the
// three the brief sketched (specs, registry, chest) — a deviation
// documented here and forwarded from Task 2's reviewer note. Either may be
// nil to skip the corresponding class of path validation: exampleState nil
// skips game.*/player.*/proposer.*/players[*].* validation, moveReader nil skips
// move.* validation. nil is also today's production default for moveReader
// until a later task wires NewGameManager to pass the real example move's
// reader; passing nil for both is convenient for isolated
// construction/registry tests that don't want to stand up a full example
// state.
func resolveLegalSpecs(specs []LegalSpec, registry map[string]*LegalPredicateConstructor,
	chest *ComponentChest, exampleState ImmutableState, moveReader PropertyReader) ([]*LegalPredicate, error) {

	// resolve is the internal resolver. insideAny is true whenever this
	// call is resolving something that is, directly or via any number of
	// constructor hops, beneath an "any" that is already being resolved.
	// The resolve closure bound and handed to a constructor (below) always
	// captures the insideAny value in effect at the point the constructor
	// was invoked, so a constructor cannot escape the depth-1 rule by
	// resolving an "any" itself: that call re-enters resolve with the same
	// insideAny=true, and resolving "any" while insideAny is an error.
	var resolve func(spec LegalSpec, insideAny bool) (*LegalPredicate, error)
	resolve = func(spec LegalSpec, insideAny bool) (*LegalPredicate, error) {
		if spec.Name == legalAnyCompositorName {
			if insideAny {
				return nil, fmt.Errorf("boardgame: legal spec %q: nested %q compositor is not allowed (any is depth-1 only, no nested any anywhere beneath another any)", spec.Name, legalAnyCompositorName)
			}
			// The subs of this "any" resolve with insideAny=true, whether
			// they are literally {Name: "any", ...} in spec.Sub or a
			// constructor that internally resolves an "any" of its own.
			boundResolve := func(sub LegalSpec) (*LegalPredicate, error) {
				return resolve(sub, true)
			}
			pred, err := resolveLegalAnySpec(spec, boundResolve)
			if err != nil {
				return nil, err
			}
			//Copy the admin policy exactly as the registry path below does:
			//legal.Any(...).WithAdminBypass() used to be silently ignored.
			pred.AdminPolicy = spec.AdminPolicy
			return pred, nil
		}

		ctor, ok := registry[spec.Name]
		if !ok {
			return nil, fmt.Errorf("boardgame: legal spec %q: unknown predicate name %q", spec.Name, spec.Name)
		}

		// The resolve closure handed to this constructor carries forward
		// the CURRENT insideAny — so if this constructor is itself being
		// resolved as a sub of an "any" (insideAny is already true), any
		// "any" it resolves internally is caught too.
		boundResolve := func(sub LegalSpec) (*LegalPredicate, error) {
			return resolve(sub, insideAny)
		}

		pred, err := ctor.Constructor(spec, chest, boundResolve)
		if err != nil {
			return nil, fmt.Errorf("boardgame: legal spec %q: constructor failed: %w", spec.Name, err)
		}
		if pred == nil {
			return nil, fmt.Errorf("boardgame: legal spec %q: constructor returned a nil predicate", spec.Name)
		}
		pred.AdminPolicy = spec.AdminPolicy
		if pred.Reads == nil && !pred.opaque {
			// Derived reads (legal_reads.go): a predicate that leaves Reads
			// unset declares every path-shaped arg. Done here, per
			// constructor, so a parent built from resolved children
			// unions their derived reads.
			args := pred.Args
			if len(args) == 0 {
				args = spec.Args
			}
			pred.Reads = legalReadsFromArgs(args)
		}
		return pred, nil
	}

	result := make([]*LegalPredicate, 0, len(specs))
	for _, spec := range specs {
		pred, err := resolve(spec, false)
		if err != nil {
			return nil, err
		}
		// Belt-and-suspenders: walk the resolved predicate tree itself,
		// independent of how it was built, and reject a nested "any" a
		// hand-built *LegalPredicate might have smuggled past resolve
		// entirely (a constructor that builds a LegalPredicate struct
		// literal rather than calling resolve).
		if err := checkNoNestedAny(pred); err != nil {
			return nil, fmt.Errorf("boardgame: legal spec %q: %w", spec.Name, err)
		}
		sealLegalPredicate(pred, spec.Args)
		if err := validateLegalPredicateForBoot(pred, exampleState, moveReader); err != nil {
			return nil, fmt.Errorf("boardgame: legal spec %q: %w", spec.Name, err)
		}
		result = append(result, pred)
	}
	return result, nil
}

func validateLegalPredicateForBoot(pred *LegalPredicate, exampleState ImmutableState, moveReader PropertyReader) error {
	if pred == nil {
		return nil
	}
	switch pred.AdminPolicy {
	case LegalAdminEvaluate:
	case LegalAdminBypass:
		if !pred.UsesProposer {
			return fmt.Errorf("predicate %q uses AdminBypass without declaring proposer dependence", pred.Name)
		}
		for _, read := range pred.Reads {
			parsed, err := parseLegalPath(read.Path)
			if err != nil || (parsed.kind != pathProposer && parsed.kind != pathMove) {
				return fmt.Errorf("predicate %q uses AdminBypass but read %q is neither proposer-scoped nor a move field", pred.Name, read.Path)
			}
		}
	default:
		return fmt.Errorf("predicate %q has unknown admin policy %q", pred.Name, pred.AdminPolicy)
	}
	if err := validateLegalReadsForBoot(pred.Reads, exampleState, moveReader); err != nil {
		return err
	}
	declaredReads := make(map[LegalPropPath]bool, len(pred.Reads))
	valueReads := make(map[LegalPropPath]bool, len(pred.Reads))
	for _, read := range pred.Reads {
		declaredReads[read.Path] = true
		if read.Facet == LegalFacetValues {
			valueReads[read.Path] = true
		}
	}
	paths := make([]string, 0, len(pred.RequiredReadTypes))
	for path := range pred.RequiredReadTypes {
		if !declaredReads[path] {
			return fmt.Errorf("predicate %q requires type metadata for undeclared read %q", pred.Name, path)
		}
		if _, duplicated := pred.AllowedReadTypes[path]; duplicated {
			return fmt.Errorf("predicate %q declares both RequiredReadTypes and AllowedReadTypes for %q", pred.Name, path)
		}
		paths = append(paths, string(path))
	}
	sort.Strings(paths)
	for _, rawPath := range paths {
		path := LegalPropPath(rawPath)
		expected := pred.RequiredReadTypes[path]
		if expected == TypeIllegal {
			return fmt.Errorf("predicate %q has an illegal RequiredReadTypes contract for %q", pred.Name, path)
		}
		if err := validateLegalPathType(path, expected, exampleState, moveReader); err != nil {
			return err
		}
	}
	paths = paths[:0]
	for path := range pred.AllowedReadTypes {
		if !declaredReads[path] {
			return fmt.Errorf("predicate %q allows type metadata for undeclared read %q", pred.Name, path)
		}
		paths = append(paths, string(path))
	}
	sort.Strings(paths)
	for _, rawPath := range paths {
		path := LegalPropPath(rawPath)
		allowed := pred.AllowedReadTypes[path]
		if len(allowed) == 0 {
			return fmt.Errorf("predicate %q has an empty AllowedReadTypes contract for %q", pred.Name, path)
		}
		seenTypes := make(map[PropertyType]bool, len(allowed))
		for _, candidate := range allowed {
			if candidate == TypeIllegal {
				return fmt.Errorf("predicate %q allows TypeIllegal for %q", pred.Name, path)
			}
			if seenTypes[candidate] {
				return fmt.Errorf("predicate %q repeats PropertyType %v in AllowedReadTypes for %q", pred.Name, candidate, path)
			}
			seenTypes[candidate] = true
		}
		if err := validateLegalPathTypes(path, allowed, exampleState, moveReader); err != nil {
			return err
		}
	}
	componentFieldTypes := make(map[string]PropertyType)
	for _, requirement := range pred.RequiredComponentFields {
		if !valueReads[requirement.StackPath] {
			return fmt.Errorf("predicate %q requires component field %q on %q without declaring a Values read", pred.Name, requirement.Field, requirement.StackPath)
		}
		if err := validateLegalComponentField(requirement, exampleState, moveReader, componentFieldTypes); err != nil {
			return fmt.Errorf("predicate %q: %w", pred.Name, err)
		}
	}
	for _, sub := range pred.Sub {
		if err := validateLegalPredicateForBoot(sub, exampleState, moveReader); err != nil {
			return err
		}
	}
	return nil
}

func validateLegalComponentField(requirement LegalComponentFieldRequirement, exampleState ImmutableState, moveReader PropertyReader, comparableTypes map[string]PropertyType) error {
	if requirement.Field == "" {
		return fmt.Errorf("component field requirement for %q has an empty field name", requirement.StackPath)
	}
	if len(requirement.AllowedTypes) == 0 {
		return fmt.Errorf("component field %q on %q has no allowed types", requirement.Field, requirement.StackPath)
	}
	seen := make(map[PropertyType]bool, len(requirement.AllowedTypes))
	for _, allowed := range requirement.AllowedTypes {
		if allowed == TypeIllegal {
			return fmt.Errorf("component field %q on %q allows TypeIllegal", requirement.Field, requirement.StackPath)
		}
		if seen[allowed] {
			return fmt.Errorf("component field %q on %q repeats PropertyType %v", requirement.Field, requirement.StackPath, allowed)
		}
		seen[allowed] = true
	}
	if err := validateLegalPathType(requirement.StackPath, TypeStack, exampleState, moveReader); err != nil {
		return err
	}
	parsed, err := parseLegalPath(requirement.StackPath)
	if err != nil {
		return err
	}
	if parsed.hasComponent() {
		return fmt.Errorf("component field %q on %q: the stack path itself selects a component; component field requirements support one component hop only", requirement.Field, requirement.StackPath)
	}
	var readers []PropertyReader
	switch parsed.kind {
	case pathGame:
		readers = []PropertyReader{exampleState.ImmutableGameState().Reader()}
	case pathPlayer, pathProposer, pathPlayersMoveField:
		players := exampleState.ImmutablePlayerStates()
		if len(players) == 0 {
			return fmt.Errorf("component field %q on %q cannot be validated: example state has no players", requirement.Field, requirement.StackPath)
		}
		readers = make([]PropertyReader, 0, len(players))
		for _, player := range players {
			readers = append(readers, player.Reader())
		}
	case pathMove:
		readers = []PropertyReader{moveReader}
	case pathPlayersAll:
		return fmt.Errorf("component field %q on %q uses a quantifier-only stack path", requirement.Field, requirement.StackPath)
	}
	var decks []*Deck
	seenDecks := make(map[*Deck]bool)
	for _, reader := range readers {
		deck, err := legalComponentDeck(parsed, reader)
		if err != nil {
			return fmt.Errorf("cannot resolve deck for component field %q on %q: %w", requirement.Field, requirement.StackPath, err)
		}
		if !seenDecks[deck] {
			seenDecks[deck] = true
			decks = append(decks, deck)
		}
	}
	for _, deck := range decks {
		components := deck.Components()
		if len(components) == 0 {
			return fmt.Errorf("cannot validate component field %q on %q: stack deck has no components", requirement.Field, requirement.StackPath)
		}
		for i, component := range components {
			if component == nil || component.Values() == nil || component.Values().Reader() == nil {
				return fmt.Errorf("component field %q on %q: deck component %d has no values reader", requirement.Field, requirement.StackPath, i)
			}
			actual, ok := component.Values().Reader().Props()[requirement.Field]
			if !ok {
				return fmt.Errorf("component field %q does not exist on %q deck component %d", requirement.Field, requirement.StackPath, i)
			}
			allowed := false
			for _, candidate := range requirement.AllowedTypes {
				if actual == candidate {
					allowed = true
					break
				}
			}
			if !allowed {
				return fmt.Errorf("component field %q on %q deck component %d has PropertyType %v, expected one of %v", requirement.Field, requirement.StackPath, i, actual, requirement.AllowedTypes)
			}
			if requirement.ComparableTypeGroup != "" {
				if previous, ok := comparableTypes[requirement.ComparableTypeGroup]; ok && previous != actual {
					return fmt.Errorf("component field %q on %q has PropertyType %v, which is not comparable with %v in group %q", requirement.Field, requirement.StackPath, actual, previous, requirement.ComparableTypeGroup)
				}
				comparableTypes[requirement.ComparableTypeGroup] = actual
			}
			if actual == TypeEnum && requirement.RequiredEnumValue != nil {
				value, err := component.Values().Reader().ImmutableEnumProp(requirement.Field)
				if err != nil || value == nil || value.Enum() == nil || value.Enum().ValueFromString(*requirement.RequiredEnumValue) == enum.IllegalValue {
					return fmt.Errorf("component field %q on %q deck component %d does not define enum value %q", requirement.Field, requirement.StackPath, i, *requirement.RequiredEnumValue)
				}
			}
		}
	}
	return nil
}

func legalComponentDeck(parsed parsedLegalPath, reader PropertyReader) (*Deck, error) {
	if reader == nil {
		return nil, fmt.Errorf("property reader was nil")
	}
	if parsed.boardIndexField == "" {
		stack, err := reader.ImmutableStackProp(parsed.prop)
		if err != nil || stack == nil || stack.Deck() == nil {
			return nil, fmt.Errorf("stack property %q was unavailable: %v", parsed.prop, err)
		}
		return stack.Deck(), nil
	}
	board, err := reader.ImmutableBoardProp(parsed.prop)
	if err != nil || board == nil || board.Len() == 0 {
		return nil, fmt.Errorf("board property %q was unavailable: %v", parsed.prop, err)
	}
	space := board.ImmutableSpaceAt(0)
	if space == nil || space.Deck() == nil {
		return nil, fmt.Errorf("board property %q had no component deck", parsed.prop)
	}
	return space.Deck(), nil
}

// checkNoNestedAny walks pred's Sub tree (the already-resolved
// *LegalPredicate structure, not LegalSpec) and returns an error if any
// "any" node has another "any" node anywhere among its descendants. This is
// independent of, and a backstop for, resolve's insideAny enforcement
// above: it catches a constructor that hand-assembles a *LegalPredicate
// (Name: "any", Sub: [...]) containing a nested "any" without ever routing
// through the resolve closure it was given.
func checkNoNestedAny(pred *LegalPredicate) error {
	var walk func(p *LegalPredicate, insideAny bool) error
	walk = func(p *LegalPredicate, insideAny bool) error {
		if p == nil {
			return nil
		}
		isAny := p.Name == legalAnyCompositorName
		if isAny && insideAny {
			return fmt.Errorf("resolved predicate %q: nested %q compositor is not allowed (any is depth-1 only, no nested any anywhere beneath another any)", p.Name, legalAnyCompositorName)
		}
		for _, sub := range p.Sub {
			if err := walk(sub, insideAny || isAny); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(pred, false)
}

// resolveLegalAnySpec resolves an "any"-named spec into the built-in
// any-compositor predicate: at least 2 subs required. Its Reads is the
// union of its children's Reads, its Cost the max of its children's Cost,
// and its Evaluate implements the Kleene truth table (spec §6): any child
// Pass -> Pass; else if any child Unknown -> Unknown; else Fail. Both
// non-Pass outcomes carry the spec's Message key if set, else the
// "legal.any_failed" template (see evalLegalAnyKleene).
//
// resolve is expected to already be bound (by the caller, resolveLegalSpecs)
// so that resolving any of spec's subs — including a nested "any", however
// it's reached — is treated as inside this "any"; resolveLegalAnySpec does
// not itself re-check subSpec.Name against "any" literally, since that
// literal check is bypassable by a constructor that resolves an "any"
// internally rather than naming it directly in Sub. See resolveLegalSpecs's
// doc comment for the full depth-1 enforcement rationale.
func resolveLegalAnySpec(spec LegalSpec, resolve func(LegalSpec) (*LegalPredicate, error)) (*LegalPredicate, error) {
	if len(spec.Sub) < 2 {
		return nil, fmt.Errorf("boardgame: legal spec %q: %q compositor requires at least 2 sub-specs, got %d", spec.Name, legalAnyCompositorName, len(spec.Sub))
	}

	subs := make([]*LegalPredicate, 0, len(spec.Sub))
	for _, subSpec := range spec.Sub {
		sub, err := resolve(subSpec)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}

	template := spec.Message
	if template == "" {
		template = legalAnyFailedTemplate
	}

	requiredTypes, allowedTypes, err := unionLegalReadTypes(subs)
	if err != nil {
		return nil, fmt.Errorf("boardgame: legal spec %q: %w", spec.Name, err)
	}

	usesProposer := false
	for _, sub := range subs {
		if sub.UsesProposer {
			usesProposer = true
		}
	}

	return &LegalPredicate{
		Name:              legalAnyCompositorName,
		UsesProposer:      usesProposer,
		Reads:             unionLegalReads(subs),
		RequiredReadTypes: requiredTypes,
		AllowedReadTypes:  allowedTypes,
		Cost:              maxLegalCost(subs),
		Sub:               subs,
		EmittedTemplates:  []string{template},
		// The compositor's own Fail/Unknown Message never carries bindings
		// (evalLegalAnyKleene), so its template body — default or
		// WithMessage retarget — may not reference any placeholder.
		EmittedBindings: map[string][]string{template: nil},
		Evaluate: func(ctx LegalContext) LegalVerdict {
			return evalLegalAnyKleene(subs, ctx, template)
		},
	}, nil
}

// evalLegalAnyKleene implements the Kleene truth table for the "any"
// compositor (spec §6): any child Pass -> Pass; else if any child Unknown
// -> Unknown; else Fail (all children Fail). Both non-Pass outcomes carry a
// LegalMessage built from template (the spec's Message override, or the
// "legal.any_failed" default) — LegalVerdict explicitly permits a Message on
// LegalUnknown, and an Unknown here means "could not confirm that any
// alternative holds", which renders to the player exactly like the all-Fail
// case; the Unknown's Reason additionally names the FIRST unknown
// sub-predicate for logs/debugging (footgun-batch F6: previously the Unknown
// verdict carried only a bare anonymous Reason and dropped the template
// entirely). Each child is evaluated via evalLegalPredicate so a panicking
// or invalid-verdict child degrades to Unknown for that child rather than
// propagating.
func evalLegalAnyKleene(subs []*LegalPredicate, ctx LegalContext, template string) LegalVerdict {
	sawUnknown := false
	var firstUnknown *LegalPredicate
	for _, sub := range subs {
		v := evalLegalPredicate(sub, ctx)
		switch v.Outcome {
		case LegalPass:
			return LegalVerdict{Outcome: LegalPass}
		case LegalUnknown:
			if !sawUnknown {
				firstUnknown = sub
			}
			sawUnknown = true
		}
	}
	if sawUnknown {
		name := "<nil>"
		if firstUnknown != nil {
			name = firstUnknown.Name
		}
		return LegalVerdict{
			Outcome: LegalUnknown,
			Message: &LegalMessage{Template: template},
			Reason:  fmt.Sprintf("sub-predicate %q of %q was unknown", name, legalAnyCompositorName),
		}
	}
	return LegalVerdict{
		Outcome: LegalFail,
		Message: &LegalMessage{Template: template},
	}
}

// unionLegalReads returns the de-duplicated union of every predicate in
// subs's Reads, in first-seen order.
func unionLegalReads(subs []*LegalPredicate) []LegalRead {
	seen := make(map[LegalRead]bool)
	var out []LegalRead
	for _, sub := range subs {
		for _, r := range sub.Reads {
			if !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// unionLegalReadTypes preserves the strongest honest type contract for each
// read of a compositor. Conflicting child contracts are rejected: the same
// state path cannot simultaneously be an int for one alternative and a bool
// for another when both alternatives may be evaluated.
func unionLegalReadTypes(subs []*LegalPredicate) (map[LegalPropPath]PropertyType, map[LegalPropPath][]PropertyType, error) {
	required := make(map[LegalPropPath]PropertyType)
	allowed := make(map[LegalPropPath][]PropertyType)
	for _, sub := range subs {
		for path, expected := range sub.RequiredReadTypes {
			if prior, ok := required[path]; ok && prior != expected {
				return nil, nil, fmt.Errorf("composed predicates require conflicting types for %q (%v and %v)", path, prior, expected)
			}
			if choices, ok := allowed[path]; ok && !propertyTypeAllowed(expected, choices) {
				return nil, nil, fmt.Errorf("composed predicates require conflicting types for %q (%v and one of %v)", path, expected, choices)
			}
			delete(allowed, path)
			required[path] = expected
		}
		for path, choices := range sub.AllowedReadTypes {
			if expected, ok := required[path]; ok {
				if !propertyTypeAllowed(expected, choices) {
					return nil, nil, fmt.Errorf("composed predicates require conflicting types for %q (%v and one of %v)", path, expected, choices)
				}
				continue
			}
			if prior, ok := allowed[path]; ok {
				choices = intersectPropertyTypes(prior, choices)
				if len(choices) == 0 {
					return nil, nil, fmt.Errorf("composed predicates have disjoint allowed types for %q", path)
				}
			}
			allowed[path] = append([]PropertyType(nil), choices...)
		}
	}
	if len(required) == 0 {
		required = nil
	}
	if len(allowed) == 0 {
		allowed = nil
	}
	return required, allowed, nil
}

func propertyTypeAllowed(expected PropertyType, allowed []PropertyType) bool {
	for _, candidate := range allowed {
		if candidate == expected {
			return true
		}
	}
	return false
}

func intersectPropertyTypes(left, right []PropertyType) []PropertyType {
	var result []PropertyType
	for _, candidate := range left {
		if propertyTypeAllowed(candidate, right) && !propertyTypeAllowed(candidate, result) {
			result = append(result, candidate)
		}
	}
	return result
}

// maxLegalCost returns the highest LegalCost among subs. subs must be
// non-empty.
func maxLegalCost(subs []*LegalPredicate) LegalCost {
	max := subs[0].Cost
	for _, sub := range subs[1:] {
		if sub.Cost > max {
			max = sub.Cost
		}
	}
	return max
}

// validateLegalReadsForBoot validates every path in reads via
// validateLegalPath, skipping a given Read if the validation target it
// needs is nil: a move.* Read is skipped if moveReader is nil, and a
// game.*/player.*/proposer.*/players[*].* Read is skipped if exampleState is nil. A
// malformed path (one that fails to parse at all) is always an error,
// regardless of exampleState/moveReader.
func validateLegalReadsForBoot(reads []LegalRead, exampleState ImmutableState, moveReader PropertyReader) error {
	for _, r := range reads {
		parsed, err := parseLegalPath(r.Path)
		if err != nil {
			return err
		}
		if parsed.kind == pathMove {
			if moveReader == nil {
				continue
			}
		} else if exampleState == nil {
			continue
		}
		if err := validateLegalPath(r.Path, exampleState, moveReader); err != nil {
			return err
		}
	}
	return nil
}

// evalLegalPredicate is the sole sanctioned way to run a *LegalPredicate's
// Evaluate: it enforces the predicate's declared Reads (legal_reads.go) and
// fails closed. Enforcement, for every non-opaque predicate:
//
//   - The move is withheld: a predicate whose Reads declare no
//     move-dependent path is evaluated with ctx.Move == nil, so its verdict
//     can only depend on what the field-independent memo key covers.
//   - ctx.ResolvePath is scoped to the declared Reads; resolving any other
//     path makes the whole verdict LegalUnknown{Reason: "undeclared read:
//     ..."}, whatever Evaluate returns afterwards.
//
// Failure modes, all converted to LegalUnknown rather than propagating:
//
//   - p is nil, or p.Evaluate is nil: LegalUnknown naming p.
//   - p.Evaluate panics: recovered. If the move was withheld (or ctx.Move was
//     already nil and p declares no move read), the panic is assumed to be an
//     undeclared touch of ctx.Move and reported as
//     LegalUnknown{Reason: "undeclared move read: ..."} (spec §1's "Runtime
//     guard"). Any other panic is reported as LegalUnknown with the
//     predicate's Name and the recovered value in Reason.
//   - p.Evaluate returns a zero-value (LegalOutcome-invalid) LegalVerdict:
//     LegalUnknown{Reason: "predicate returned invalid verdict"} — a
//     forgotten Outcome must never silently read as legal.
func evalLegalPredicate(p *LegalPredicate, ctx LegalContext) (verdict LegalVerdict) {
	if p == nil {
		return LegalVerdict{Outcome: LegalUnknown, Reason: "predicate was nil"}
	}
	if p.Evaluate == nil {
		return LegalVerdict{Outcome: LegalUnknown, Reason: fmt.Sprintf("predicate %q has no Evaluate function", p.Name)}
	}
	if ctx.ProposerPlayerIndex == AdminPlayerIndex && p.AdminPolicy == LegalAdminBypass {
		return LegalVerdict{Outcome: LegalPass}
	}

	var enforcement *legalReadEnforcement
	if !p.opaque {
		scope := p.readScope
		if scope == nil {
			// Not sealed at boot (a hand-built predicate evaluated outside a
			// plan): derive the same scope without mutating p, which may be
			// shared across goroutines.
			reads := p.Reads
			if reads == nil {
				reads = legalReadsFromArgs(p.Args)
			}
			scope = newLegalReadScope(reads)
		}
		enforcement = &legalReadEnforcement{predicate: p.Name, scope: scope, moveWithheld: !scope.readsMove}
		if enforcement.moveWithheld {
			ctx.Move = nil
		}
	}
	ctx.reads = enforcement

	defer func() {
		r := recover()
		if enforcement != nil && enforcement.violation != "" {
			verdict = enforcement.violationVerdict()
			return
		}
		if r == nil {
			return
		}
		if ctx.Move == nil && (enforcement == nil || enforcement.moveWithheld) {
			verdict = LegalVerdict{Outcome: LegalUnknown, Reason: fmt.Sprintf("undeclared move read: predicate %q panicked while evaluated without the move, which it receives only if its Reads declare a move-dependent path: %v", p.Name, r)}
			return
		}
		verdict = LegalVerdict{Outcome: LegalUnknown, Reason: fmt.Sprintf("predicate %q panicked: %v", p.Name, r)}
	}()

	v := p.Evaluate(ctx)
	if v.Outcome == legalOutcomeInvalid {
		return LegalVerdict{Outcome: LegalUnknown, Reason: "predicate returned invalid verdict"}
	}
	return v
}

// legalReadsIncludeMovePath reports whether reads contains at least one
// path that reads the move (legalPathReadsMove): a move.* path, a
// players[move.<Field>].* path (spec §3), or a path with a [move.<Field>]
// board index or component selector. The non-move.* kinds resolve to a
// value that depends on the move's own <Field>, so a predicate reading one
// is field-dependent by construction exactly like a bare move.* read — it
// must land in the plan's
// field-dependent bucket (buildLegalPlanFromPredicates, legal_plan.go) and
// count as a declared move read for evalLegalPredicate's nil-Move panic
// guard, above. A malformed path is treated as not a move path
// (parseLegalPath's error is ignored here — reads that failed to parse are
// a construction-time bug caught by resolveLegalSpecs' boot-time
// validation, not something evalLegalPredicate should mask or amplify).
func legalReadsIncludeMovePath(reads []LegalRead) bool {
	for _, r := range reads {
		if legalPathReadsMove(r.Path) {
			return true
		}
	}
	return false
}

// legalReadsIncludeMovePlayerPath reports whether reads contains a
// "player.X" path. Such a read resolves against the move's player
// (legalMovePlayerIndex), which is state-derived in every turn-based phase
// but comes from the move's on-behalf-of player when an admin proposes
// during a wildcard current-player phase. The plan therefore keys its
// field-independent memo on that resolved player and marks the ledger entry
// field-dependent in exactly that case.
func legalReadsIncludeMovePlayerPath(reads []LegalRead) bool {
	for _, r := range reads {
		if parsed, err := parseLegalPath(r.Path); err == nil && parsed.kind == pathPlayer {
			return true
		}
	}
	return false
}
