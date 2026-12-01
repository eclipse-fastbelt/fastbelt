# Step 5 – `pluginapi`: `BuildArtifacts` and `Language`, remove `astinit`

Read `TASK.md` (section "Summary") first.

## Work

1. Turn `Language` into an interface: `LanguageID()`, `Entry()`, `Patterns() collections.List[string]`,
   `EntryMode() tokens.TokenMode`, `EntryRule() ast.ParserRule`.
2. Turn `BuildArtifacts` into an interface: `InputDir()`, `OutputDir()`, `Package()`,
   `Languages()`, `TokenTypes()`, `TokenModes()`, `Sources()`, `Types()` (all `collections.List[...]`),
   `Grammar() ast.Grammar`, `TokenDeclaration(tokens.TokenType) ast.TokenDeclaration`.
3. Add `seals.go` with `BuildArtifactsSeal` and `LanguageSeal`.
4. Implementations in `internal/artifacts`; the token-declaration map becomes a plain field.
   Move assembling the artifacts into `internal/artifacts` if that is simpler than doing it in `cmd`.
5. Delete `internal/artifacts/astinit` completely and the `init()` in `pluginapi/pluginapi.go`;
   adapt `pluginapi_test.go` (or move its content to `internal/artifacts`).
6. `Plugin` stays `Name() string` + `Build(artifacts BuildArtifacts) error`.
7. Adapt `cmd/build.go`, `cmd/build_test.go` and the example test.

## Tests

- Rewrite `languages_test.go` against the public interfaces.
- `TokenDeclaration` returns a true nil for EOF and keywords without declaration.
- `go list -deps ./pluginapi/...` contains no `internal/artifacts` package any more.
