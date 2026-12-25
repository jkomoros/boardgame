/**
 * The state version one bundle installs.
 *
 * `Game.Version` is NOT that version: the server serializes every bundle's
 * game with the game's HEAD version, so in a multi-bundle catch-up (or a
 * range that ends behind head) all bundles carry the same `Game.Version`.
 * The move that produced the bundle's state is the per-bundle identity; its
 * `Version` is "the state version produced by the move".
 *
 * A bundle with no move (first load, or a re-view of the current state as a
 * different player) has only the game to go by, so it falls back to head.
 * Callers that need head as a fetch target should keep reading `Game.Version`
 * directly.
 */
export function bundleStateVersion(bundle: {
  readonly move: { readonly Version: number } | null;
  readonly game: { readonly Version: number };
}): number {
  return bundle.move?.Version ?? bundle.game.Version;
}
