# Step 3 – `pluginapi/ast` as sealed interfaces

Read `TASK.md` (section "Summary") first.

## Goal

All AST node types and `SourceFile` are sealed interfaces with getters; `Location` stays a value struct;
the `astinit` hooks for container and location are gone.

## Work

1. Turn every node struct in `declarations.go`, `elements.go` and `tokens.go` into an interface embedding `Node`
   (`Container() Node`, `Location() Location`) plus one getter per former field; slices become
   `collections.List[...]`.
2. Unions (`Element`, `Assignable`, `AbstractRule`, `AbstractRuleWithBody`, `AbstractRuleWithReturnType`,
   `AbstractTokenRule`, `TokenDeclaration`, `TokenContent`, `TokenModeMember`, `FieldType`) keep their marker
   methods and get the shared getters listed in `TASK.md` ("Union getters").
3. Add `seals.go`: one exported `<Type>Seal` per concrete node type, embedding the seals of all unions the type
   belongs to (and the node seal). Check: no interface's method set is a superset of another's.
4. `SourceFile` becomes an interface (`Path()`, `Text()`, `LineColumn(offset)`); its implementation and
   `NewSourceFile` move to `internal/artifacts`. `Location.Source` is typed `SourceFile`; `Location.Text()`
   still returns `""` if `Source == nil`.
5. Delete `pluginapi/ast/hooks.go`, `hooks_test.go`, `node.go`'s unexported setter machinery and
   `astinit.SetContainer`/`SetLocation`. Container and location become implementation fields.
6. Implementation structs in `internal/artifacts`; adapt `grammar.go`. Move the `LineColumn` tests from
   `pluginapi/ast/source_test.go` to `internal/artifacts`.
7. Adapt `cmd/build.go` (`NewSourceFile`), `pluginapi.Language.EntryRule`, `pluginapi.BuildArtifacts`
   (`Sources`, `Grammar`, token-declaration map typed `ast.TokenDeclaration`), `pluginapi/types` fields linking
   to AST nodes.

## Tests

- Rewrite `grammar_test.go`, `elements_test.go`, `ast_completeness_test.go` against the public interfaces.
- `ast_completeness_test.go` must keep detecting grammar constructs not mirrored by the API (adapt its
  reflection to interface method sets if needed).
- A type-switch test: a `switch` over all `Element` cases (in an order where a superset problem would show up,
  e.g. `CompositeRule` before `ParserRule` for `AbstractRule`) picks the right case.
