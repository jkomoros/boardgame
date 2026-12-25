# Historical notes

These are working notes, plans and post-mortems from earlier phases of the
project, mostly written in February 2026. They are kept for context only:
**they describe the code as it was then, not as it is now.** File names,
APIs, commands and paths in them may no longer exist. For current
documentation start at the [README](../../README.md), the
[tutorial](../../TUTORIAL.md) and the guides in [docs/](..).

They were moved here from the repository root and `server/static/` in
December 2026. Some mention files that were deleted at the same time
(`verify-expansion.js`, `test_alias_critique/`,
`server/static/sw-precache-config.cjs`); those are in Git history.

## Lit 3 client migration (Polymer → Lit 3 + TypeScript)

- [MIGRATION_PLAN.md](MIGRATION_PLAN.md) — phase checklist for the migration
- [PHASE3_MIGRATION_SUMMARY.md](PHASE3_MIGRATION_SUMMARY.md) — animation components migration
- [CRITIQUE_FIXES_SUMMARY.md](CRITIQUE_FIXES_SUMMARY.md) — fixes from the post-phase-3 review
- [MIGRATION_CRITIQUE.md](MIGRATION_CRITIQUE.md) — review of the migration and recommendations
- [BREAKING_CHANGES.md](BREAKING_CHANGES.md) — breaking changes for external game renderers at the time of the migration (the current migration guide is [server/static/GAME_RENDERER_MIGRATION.md](../../server/static/GAME_RENDERER_MIGRATION.md))
- [PAPER_ELEMENTS_HYBRID_MIGRATION_RESEARCH.md](PAPER_ELEMENTS_HYBRID_MIGRATION_RESEARCH.md) — research on replacing paper elements
- [MD3_STYLING_IMPROVEMENTS.md](MD3_STYLING_IMPROVEMENTS.md) — Material Design 3 styling pass

## Redux modernization

- [MIGRATION_SUMMARY.md](MIGRATION_SUMMARY.md) — `boardgame-ajax` → Redux thunks
- [IMPROVEMENT_PLAN.md](IMPROVEMENT_PLAN.md) — plan to move API handling into Redux state
- [REDUX_ARCHITECTURE.md](REDUX_ARCHITECTURE.md) — patterns and the planned state shape (the store has since diverged; see `server/static/src/store.ts`)
- [REDUX_MIGRATION_COMPLETE.md](REDUX_MIGRATION_COMPLETE.md) and phase reports
  [1](REDUX_PHASE1_COMPLETE.md), [2](REDUX_PHASE2_COMPLETE.md),
  [3](REDUX_PHASE3_COMPLETE.md), [4](REDUX_PHASE4_COMPLETE.md),
  [5](REDUX_PHASE5_COMPLETE.md)

## Go generics exploration (not adopted)

- [IDIOMATIC_GENERICS_DESIGN.md](IDIOMATIC_GENERICS_DESIGN.md) — proposed generic `State`/`GameDelegate` API with code generation; never implemented
- [GENERICS_MIGRATION_PLAN.md](GENERICS_MIGRATION_PLAN.md) — migration plan for that proposal
- [go-generics-patterns-research.md](go-generics-patterns-research.md) — survey of generics patterns
- [type_casting_analysis.md](type_casting_analysis.md) — inventory of type assertions at the time

## Development environment and testing

- [SETUP_GUIDE.md](SETUP_GUIDE.md) — old local setup guide (current: [QUICK_START.md](../../QUICK_START.md))
- [BACKEND_SETUP_ISSUE.md](BACKEND_SETUP_ISSUE.md) — a backend setup problem and its workaround
- [E2E_TESTING_PLAN.md](E2E_TESTING_PLAN.md) and [E2E_TESTING_RESULTS.md](E2E_TESTING_RESULTS.md) — first Playwright testing pass
- [PLAYWRIGHT_MCP_FIX.md](PLAYWRIGHT_MCP_FIX.md) — why `.playwright-mcp-config.json` exists
