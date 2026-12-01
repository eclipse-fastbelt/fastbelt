# Prompt

The pluginapi currently is made of structs, which needs attention when working with it because previous plugins
could change the BuildArtifacts. Make the types read-only. One idea is to turn the structs into interfaces with
getters and to replace slice fields `[]T`.

# Summary

Result of the design discussion. These decisions are binding for all steps in `tasks/`.

## Goal and protection level

- Changing the artifacts **by accident** must be a compile-time error.
- No protection against `reflect`/`unsafe`, no deep copy per plugin, no runtime fingerprint check.
- No plugins exist yet (`plugins/` only has `doc.go`), so the API may break freely.

## Shape of the types

- Every struct in `pluginapi`, `pluginapi/tokens`, `pluginapi/ast` and `pluginapi/types` becomes an
  **interface with getters**: `BuildArtifacts`, `Language`, `tokens.TokenType`, `tokens.TokenMode`,
  `tokens.TokenModeMember`, `tokens.TokenCommand`, all AST node types, `ast.SourceFile`, `types.Type`,
  `types.Field`, `types.FieldType`.
- Getter names follow Go style: the field name becomes the method name (`Name()`, `Synthetic()`, `Entry()`,
  `Members()`), no `Get`/`Is` prefix.
- **Stay as they are:**
  - small value types: `ast.Location` keeps exported fields `Source`, `Start`, `End` and `Text()`; `Source` is
    now typed as the `ast.SourceFile` interface;
  - enum-like types: `Cardinality`, `AssignmentOperator`, `ActionOperator`, `Associativity`, `Primitive`,
    `tokens.TokenKind`, `tokens.Modifier`, `tokens.CommandKind`, `types.FieldTypeKind`.
- The `Plugin` interface is unchanged: `Name() string` plus `Build(artifacts BuildArtifacts) error`
  (`BuildArtifacts` is now an interface). No `context.Context`.

## Slices: `collections.List[T]`

- New file `util/collections/list.go` (no such type exists in the repo yet):
  ```go
  type List[T any] struct{ s []T }   // zero value is an empty list

  func NewList[T any](s []T) List[T] // wraps without copying; the caller must not modify s afterwards
  func (l List[T]) Len() int
  func (l List[T]) At(i int) T       // panics when out of range, like slice indexing
  func (l List[T]) All() iter.Seq2[int, T]
  func (l List[T]) Values() iter.Seq[T]
  func (l List[T]) Slice() []T       // returns a copy
  ```
- Method names follow the `slices` package (`slices.All`, `slices.Values`), not `collections.Set.All`.
- Every `[]T` field becomes a `List[T]` getter, e.g. `Grammar.Rules() collections.List[ast.ParserRule]`,
  `Language.Patterns() collections.List[string]`.
- Doc wording "nil if none" becomes "empty (`Len() == 0`) if none".

## Sealing

- **Every** interface in all four packages is sealed with an unexported marker method (`isParserRule()`,
  `isTokenType()`, `isBuildArtifacts()`, …), so that no interface's method set is a superset of another's
  (example: without a marker, every `ParserRule` would satisfy `CompositeRule`) and type switches on interfaces
  are safe in any order.
- Implementations live in another package (`internal/artifacts`) and get the unexported methods by
  **embedding an exported zero-size seal type** from the API package:
  - one `<Type>Seal` per concrete type, in a `seals.go` per package;
  - a seal embeds the (unexported) seals of the unions the type belongs to, e.g.
    `type KeywordSeal struct{ keywordSeal; elementSeal; assignableSeal }` (exact composition up to the
    implementer, as long as an implementation embeds **exactly one** exported seal);
  - seals are documented as "embedded by Fastbelt's implementations; not for use by plugins" and grouped in the
    godoc.
- A generic `Seal[T]` does not work (embedding several instances causes an ambiguous selector, so the method is
  not promoted).

## Union getters

The ast unions expose what all their members share:

- `Element.Cardinality()`
- `AbstractRule.Name()`
- `AbstractRuleWithBody.Body()`
- `AbstractRuleWithReturnType.ReturnType()`
- `AbstractTokenRule.TokenType()` and `TokenDeclaration.TokenType()`

## Implementations and construction

- Implementations are **unexported structs with unexported fields** in `internal/artifacts`, next to the converter
  (a struct cannot have a field and a method of the same name). They are named `<type>Impl` (e.g.
  `tokenTypeImpl`) to avoid clashes with helpers, and each has a compile-time assertion
  (`var _ tokens.TokenType = (*tokenTypeImpl)(nil)`). The converter fills fields directly and wires cycles
  (container, subtypes ↔ supertypes, `Command.Target`) by assigning fields.
- Links to other artifacts are stored as **interface-typed fields**, so an absent link is a nil interface.
  Tests check absent links with `requireNilInterface` (`internal/artifacts/helpers_test.go`), not `require.Nil`,
  which also accepts a nil pointer wrapped in an interface.
- Container, location and the token-declaration map become ordinary implementation fields.
  **`internal/artifacts/astinit` is deleted**, as are `pluginapi/ast/hooks.go` and the `init()` in
  `pluginapi/pluginapi.go`.
- `ast.NewSourceFile` moves into `internal/artifacts` (with the precomputed line index); `cmd/build.go` calls it
  from there.
- Optional links must return a **true nil interface**, never a nil pointer wrapped in an interface
  (see step 6).

## Identity

- Implementations are always pointers. The promise "the same element is always the same pointer" becomes "the
  same element is always the same interface value"; `==` and map keys keep working.
- `TokenTypes().At(i).Index() == i` and `TokenModes().At(i).Index() == i` keep matching the runtime IDs.

## Testing

- Reflection test against typed nils (step 6).
- The `internal/artifacts` tests are rewritten against the **public interfaces** (e.g.
  `g.Rules().At(0).Name()`), not against implementation structs.
- New `pluginapi/plugintest` package for plugin authors (step 7).
- Explicit assertions, no golden files.

## Process

- One PR, staged bottom-up along the layering, steps `tasks/01-…` to `tasks/08-…`.
- One commit per step; every commit compiles and passes `go vet ./...` and `go test ./...`.
- Since API packages and converter are coupled, a step changes the API package **and** the matching part of
  `internal/artifacts`, `cmd` and the affected tests together.
