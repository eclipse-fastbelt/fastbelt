# Step 4 – `pluginapi/types` as sealed interfaces

Read `TASK.md` (section "Summary") first.

## Work

1. Turn `Type`, `Field` and `FieldType` into interfaces:
   - `Type`: `Name()`, `Declaration() ast.Interface`, `Extends()`, `AllSupertypes()`, `Subtypes()`,
     `OwnFields()`, `AllFields()` (all `collections.List[...]`), `ReturnedBy() collections.List[ast.ParserRule]`.
   - `Field`: `Name()`, `Owner() Type`, `Type() FieldType`, `Declaration() ast.Field`.
   - `FieldType`: `Kind() FieldTypeKind`, `Primitive() ast.Primitive`, `Target() Type` (nil unless node or
     reference), `Element() FieldType` (nil unless array), `Declaration() ast.FieldType`.
2. Add `seals.go` with `TypeSeal`, `FieldSeal`, `FieldTypeSeal`.
3. Implementation structs in `internal/artifacts`; adapt `types.go`.
4. Adapt `pluginapi.BuildArtifacts.Types`.

## Tests

- Rewrite `types_test.go` against the public interfaces; nil links checked with `require.Nil`.
