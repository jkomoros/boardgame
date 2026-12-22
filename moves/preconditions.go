package moves

import (
	"fmt"

	"github.com/jkomoros/boardgame/legal"
)

/*
This file wires Default and CurrentPlayer into the declarative legality
composition seam: PreconditionsProvider is the optional interface core
consults to derive a move type's plan, base-first contributed specs
(ContributedPreconditions) plus authored specs from WithLegalPreconditions
(DeclaredPreconditions), minus WithoutLegalPrecondition suppressions.

Every other framework move type extends the same chain: its
ContributedPreconditions is its embedded move's plus its own check (see
framework_checks.go), so any of them can be embedded by an opted-in move.
*/

// The stable names of the framework-contributed precondition checks — the
// exact names moves.Default/CurrentPlayer's ContributedPreconditions specs
// carry, and therefore the only names WithoutLegalPrecondition can meaningfully
// suppress. Pass these constants instead of raw string literals: a
// misspelled or non-contributed name is a boot error (NewGameManager's
// gauntlet validates every suppression against the move's actual
// contributed spec names), and the constants make that class of typo a
// compile-time non-issue.
type PreconditionName string

const (
	// PreconditionInPhase is the contributed phase check, present when the
	// move was configured with WithLegalPhases (including via
	// AddForPhase/AddOrderedForPhase).
	PreconditionInPhase PreconditionName = "inPhase"
	// PreconditionInProgression is the contributed move-progression check,
	// present when the move was configured with WithLegalMoveProgression
	// (including via AddOrderedForPhase).
	PreconditionInProgression PreconditionName = "inProgression"
	// PreconditionStackConstraints is the contributed source/destination
	// stack-size check, present when the move was configured with BOTH
	// WithSourceProperty and WithDestinationProperty.
	PreconditionStackConstraints PreconditionName = "stackConstraints"
	// PreconditionProposerIsCurrentPlayer is the proposer-equivalence check
	// moves.CurrentPlayer contributes on top of Default's specs. Note that
	// suppressing it on a CurrentPlayer-embedding move is a boot error in
	// its own right (CurrentPlayer.Legal's imperative check would still
	// run, desynchronizing the client ledger — embed moves.Default
	// instead), and on a Default-embedding move it is never contributed at
	// all, so suppressing it there is an unmatched-name boot error too.
	PreconditionProposerIsCurrentPlayer PreconditionName = "proposerIsCurrentPlayer"
	// PreconditionMayMoveFirstToSlot is the DEFINING atom
	// [MoveComponentToSlot] contributes when no [WithSourceSlotField] is
	// configured: "the first component of the source may go into the slot the
	// player chose". See [WithoutLegalPrecondition]'s doc for the
	// suppress-then-reauthor recipe these three constants exist for.
	PreconditionMayMoveFirstToSlot PreconditionName = "mayMoveFirstToSlot"
	// PreconditionMayMoveToSlot is the DEFINING atom [MoveComponentToSlot]
	// contributes when [WithSourceSlotField] IS configured: "the component the
	// player chose may go into the slot the player chose".
	PreconditionMayMoveToSlot PreconditionName = "mayMoveToSlot"
	// PreconditionMayMoveFirstTo is the DEFINING atom [DrawToPlayer]
	// contributes: "the first component of the draw stack may go into the
	// current player's stack".
	PreconditionMayMoveFirstTo PreconditionName = "mayMoveFirstTo"
	// PreconditionProposerIsPlayerFromMove is the actor check [AnyPlayer]
	// contributes: legal.ProposerIsPlayerFromMove("TargetPlayerIndex"),
	// evaluated for admin too. Suppressing it on an AnyPlayer move is a boot
	// error unless it is re-authored.
	PreconditionProposerIsPlayerFromMove PreconditionName = "proposerIsPlayerFromMove"
	// PreconditionPlayerBoolAt names the seat check [AnyPlayer] contributes
	// in a seated game: legal.PlayerSeatIsFilled(
	// legal.PlayerFromMove("TargetPlayerIndex")), a "playerBoolAt" spec.
	// Suppressing it on an AnyPlayer move is a boot error unless it is
	// re-authored.
	PreconditionPlayerBoolAt PreconditionName = "playerBoolAt"
)

// declaredPreconditioner is the slice of Default every suppression-aware boot
// guard needs: what the move type was configured to author and to suppress.
type declaredPreconditioner interface {
	DeclaredPreconditions() ([]legal.Spec, []string)
}

// requireDefiningPreconditionReauthored is the boot guard for the
// suppress-then-reauthor recipe (see [WithoutLegalPrecondition]).
//
// The component-moving verbs' Apply methods do not re-check their own defining
// atom imperatively; they lean on ComponentInstance.MoveTo's internal net,
// which surfaces the failure as an APPLY error on a move the framework already
// judged legal. Suppressing the defining atom exists so a game can REORDER it
// behind a gate of its own whose message should win -- not so a game can
// delete it -- so suppressing without re-authoring is a boot error naming the
// fix rather than a silently load-bearing hole.
func requireDefiningPreconditionReauthored(move declaredPreconditioner, moveTypeName string, name PreconditionName, reauthorHint string) error {

	specs, suppressions := move.DeclaredPreconditions()

	suppressed := false
	for _, suppression := range suppressions {
		if suppression == string(name) {
			suppressed = true
			break
		}
	}

	if !suppressed {
		return nil
	}

	for _, spec := range specs {
		if spec.Name == string(name) {
			return nil
		}
	}

	return fmt.Errorf("this move suppresses %q, which is %v's defining legality check, but never re-authors it. That suppression is how you REORDER the check behind a gate of your own whose message should win; it is not a way to remove it, because %v.Apply does not re-check it and would report the failure as an apply error on a move already called legal. Add %v to WithLegalPreconditions, in whatever position you want it evaluated", string(name), moveTypeName, moveTypeName, reauthorHint)
}

// PreconditionsProvider is the optional interface core consults (design spec
// §2/§3) to derive a move type's declarative precondition plan. Default
// implements it directly; CurrentPlayer overrides it to append the proposer
// atom on top of Default's own contributions.
type PreconditionsProvider interface {
	// ContributedPreconditions returns this move type's own base-first
	// specs, derived from whatever legality configuration it was given via
	// auto.Config — the exact same configuration bag the frozen imperative
	// chain already reads. A move type that received none of that
	// configuration returns nil.
	ContributedPreconditions() []legal.Spec
}

// ContributedPreconditions derives inPhase/inProgression/stackConstraints
// specs from whatever legality configuration was passed to auto.Config, ONLY
// for the configuration keys actually present: a move type configured with
// just WithLegalPhases contributes only an inPhase spec, not a zero-value
// inProgression/stackConstraints one alongside it. This mirrors, and is
// derived directly from, the exact same config bag moves.Default's frozen
// Legal() chain reads — legalPhases (WithLegalPhases), legalMoveProgression
// (WithLegalMoveProgression), and sourceProperty+destinationProperty
// (WithSourceProperty/WithDestinationProperty; see moves/with.go:8-31 and
// default.go's Legal()). Specs are returned base-first, in the same
// deterministic order the frozen chain evaluates them in (phase,
// progression, stack constraints) — see the design spec §2's "Plan assembly"
// note and §4's "base-first" ordering rule.
func (d *Default) ContributedPreconditions() []legal.Spec {

	var specs []legal.Spec

	config := d.CustomConfiguration()

	if _, ok := config[configPropLegalPhases]; ok {
		if phases := d.legalPhases(); len(phases) > 0 {
			specs = append(specs, legal.InPhase(phases...))
		}
	}

	if _, ok := config[configPropLegalMoveProgression]; ok {
		if group := d.legalMoveProgression(); group != nil {
			specs = append(specs, inProgressionSpec(d.Name()))
		}
	}

	srcName, hasSrc := config[configPropSourceProperty].(string)
	dstName, hasDst := config[configPropDestinationProperty].(string)
	//legal.StackConstraints (and the frozen chain's legalStackConstraints)
	//read both names off gameState. A spec that names a player-scoped stack
	//via the stack path grammar therefore has no honest stackConstraints
	//counterpart, so none is contributed rather than contributing one that
	//would silently resolve to nothing.
	srcPlain, srcIsGame := plainGameStackName(srcName)
	dstPlain, dstIsGame := plainGameStackName(dstName)
	if hasSrc && hasDst && srcIsGame && dstIsGame {
		specs = append(specs, legal.StackConstraints(srcPlain, dstPlain))
	}

	return specs
}

// DeclaredPreconditions returns this move type's authored specs (from
// WithLegalPreconditions, in declaration order) and suppression names (from
// WithoutLegalPrecondition), as configured via auto.Config. A nil specs return
// means there are no authored specs; LegalPlanEnabled separately reports
// whether configuration explicitly requested a plan.
func (d *Default) DeclaredPreconditions() ([]legal.Spec, []string) {
	config := d.CustomConfiguration()

	specs, _ := config[configPropPreconditions].([]legal.Spec)
	suppressions, _ := config[configPropSuppressedPreconditions].([]string)

	return specs, suppressions
}

// LegalPlanEnabled reports whether WithLegalPreconditions or
// WithoutLegalPrecondition requested a plan. It distinguishes an intentional
// zero-authored-spec plan from a move that never opted in.
func (d *Default) LegalPlanEnabled() bool {
	enabled, _ := d.CustomConfiguration()[configPropLegalPlanEnabled].(bool)
	return enabled
}

// ContributedPreconditions returns Default's own contributed specs
// (inPhase/inProgression/stackConstraints, derived from configuration) plus
// legal.ProposerIsCurrentPlayer() appended last — CurrentPlayer.Legal()'s
// proposer checks, beyond its Default.Legal() super-call (design spec §2).
func (c *CurrentPlayer) ContributedPreconditions() []legal.Spec {
	return append(c.Default.ContributedPreconditions(), legal.ProposerIsCurrentPlayer())
}

// Compile-time interface satisfaction checks.
var _ PreconditionsProvider = (*Default)(nil)
var _ PreconditionsProvider = (*CurrentPlayer)(nil)

// reauthorConstructorFor names the legal-package constructor that produces a
// spec with the given defining atom's name, so the boot guard's message can
// tell an author exactly what to paste back into WithLegalPreconditions.
func reauthorConstructorFor(name PreconditionName) string {
	switch name {
	case PreconditionMayMoveToSlot:
		return "MayMoveToSlot (or MayMoveToSameSlot for a mirrored layout)"
	case PreconditionMayMoveFirstToSlot:
		return "MayMoveFirstToSlot"
	case PreconditionMayMoveFirstTo:
		return "MayMoveFirstTo"
	}
	return string(name)
}
