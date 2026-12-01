# Step 2 – `pluginapi/tokens` as sealed interfaces

Read `TASK.md` (section "Summary") first.

## Goal

`TokenType`, `TokenMode`, `TokenModeMember` and `TokenCommand` are sealed interfaces with getters.

## Work

1. In `pluginapi/tokens`, turn the four structs into interfaces:
   - `TokenType`: `Index() int`, `Name() string`, `Aliases() collections.List[string]`, `Kind() TokenKind`,
     `Keyword() string`, `Regexp() string`, `Members() collections.List[TokenType]`, `Modifier() Modifier`,
     `Synthetic() bool`.
   - `TokenMode`: `Index() int`, `Name() string`, `Synthetic() bool`,
     `Members() collections.List[TokenModeMember]`.
   - `TokenModeMember`: `TokenType() TokenType`, `Modifier() Modifier`, `Command() TokenCommand` (nil if none).
   - `TokenCommand`: `Kind() CommandKind`, `Target() TokenMode` (nil for `CommandPop`).
   Keep the existing doc comments, moved to the getters.
2. Add `seals.go` with `TokenTypeSeal`, `TokenModeSeal`, `TokenModeMemberSeal`, `TokenCommandSeal`.
3. Add the implementation structs to `internal/artifacts` (e.g. `tokenType{ tokens.TokenTypeSeal; ... }`) and
   adapt `token_types.go` and `token_modes.go`.
4. Adapt all users: `pluginapi.BuildArtifacts` and `pluginapi.Language` (still structs in this step, fields
   now typed `[]tokens.TokenType`/`tokens.TokenMode`), `pluginapi/ast` fields linking to token types (now
   `tokens.TokenType`), `cmd`, the example test and `pluginapi/doc.go` code snippets as far as needed to compile.

## Tests

- Rewrite `token_types_test.go` and `token_modes_test.go` against the public interfaces.
- Optional links (`Command()`, `Target()` for pop) are compared with `require.Nil` on the interface value.
