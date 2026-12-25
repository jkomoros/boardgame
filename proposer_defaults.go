package boardgame

// ProposerDefaulter is implemented optionally by a move whose reasonable
// defaults depend on who proposes it, not just on the state. moves.AnyPlayer
// is the framework's one: a TargetPlayerIndex left unset (the
// ObserverPlayerIndex sentinel DefaultsForState leaves) means "the player
// proposing this", so it is filled in from the proposer.
//
// DefaultsForProposer runs at propose time: Game.ProposeMove calls it (via
// ApplyProposerDefaults) on the proposed move after checking the proposer and
// before Legal, so the move that is judged, applied and recorded is the
// defaulted one. Anything else that judges a move on a proposer's behalf
// before proposing it (the server's per-viewer forms and previews, a bot
// enumerating its options) calls ApplyProposerDefaults the same way.
//
// It must only fill in fields still at their unset defaults, never overwrite
// a value the caller chose, and must leave the move unchanged for a proposer
// it does not name (AdminPlayerIndex acts for nobody in particular). Legal
// itself never mutates the move: it judges exactly the move it is given, so
// its verdicts do not depend on which proposers asked before.
type ProposerDefaulter interface {
	DefaultsForProposer(state ImmutableState, proposer PlayerIndex)
}

// ApplyProposerDefaults fills in move's proposer-dependent defaults for
// proposer, if it implements ProposerDefaulter. It is the same step
// Game.ProposeMove takes before judging a move; call it before Legal when
// asking "may proposer make this move as they would propose it?".
func ApplyProposerDefaults(move Move, state ImmutableState, proposer PlayerIndex) {
	if move == nil || state == nil {
		return
	}
	if defaulter, ok := move.(ProposerDefaulter); ok {
		defaulter.DefaultsForProposer(state, proposer)
	}
}
