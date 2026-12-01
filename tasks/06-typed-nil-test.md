# Step 6 – Reflection test against typed nils

Read `TASK.md` (section "Summary") first.

## Goal

No getter reachable from `BuildArtifacts` returns an interface value holding a nil pointer.

## Work

1. Test in `internal/artifacts` that builds the artifacts of every grammar in the repo:
   `internal/grammar/grammar.fb`, `examples/arithmetics`, `examples/statemachine`,
   `internal/languages/{completion,json,lookahead,multilang,token_groups,token_modes}`.
2. Walk the graph via reflection: call every exported zero-argument getter of every interface value
   (and `TokenDeclaration` for every token type), iterate `collections.List` results, recurse with a visited set
   (the graph has cycles).
3. Fail if any interface-typed result is non-nil but holds a nil pointer; report the path
   (e.g. `Grammar().Rules().At(3).Body()…`).
4. If the converter needs it, add a small helper that converts a nil pointer to a nil interface and use it for
   all optional links.

## Tests

- The test itself; additionally a negative self-test with a deliberately broken fake implementation proving the
  walker detects a typed nil.
