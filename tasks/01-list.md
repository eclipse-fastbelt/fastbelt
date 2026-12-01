# Step 1 – `collections.List[T]`

Read `TASK.md` (section "Summary") first.

## Goal

A read-only, allocation-free view on a slice, used by all later steps in place of `[]T`.

## Work

1. Add `util/collections/list.go` with `List[T]`, `NewList`, `Len`, `At`, `All`, `Values`, `Slice` exactly as in
   `TASK.md`. The zero value is an empty list.
2. Doc comments: `NewList` wraps without copying (the caller must not modify the slice afterwards); `Slice`
   returns a copy; `At` panics out of range like slice indexing.
3. Mention `List` in `util/collections/doc.go`.

## Tests

- Zero value: `Len() == 0`, `All`/`Values` yield nothing, `Slice()` returns an empty (or nil, document which)
  slice.
- `Len`, `At`, `All` (indices and values in order), `Values` in order, early `break` in `range` loops.
- `Slice()` is a copy: modifying it does not change the list.
- `At` out of range panics.
