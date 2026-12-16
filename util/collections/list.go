// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package collections

import (
	"iter"
	"slices"
)

// A List is a read-only view on a slice. It offers length, random access and
// iteration, but no way to modify the elements, so it can be handed out to
// code that must not change the underlying data.
//
// The zero value is an empty list. A List is a small value type; copying it
// does not copy the elements.
type List[T any] struct {
	s []T
}

// NewList returns a [List] backed by s. The slice is wrapped, not copied: the
// caller must not modify s after the call, since the list would observe the
// change.
func NewList[T any](s []T) List[T] {
	return List[T]{s: s}
}

// Len returns the number of elements in the list.
func (l List[T]) Len() int {
	return len(l.s)
}

// At returns the element at index i. Like slice indexing, it panics if i is
// out of range.
func (l List[T]) At(i int) T {
	return l.s[i]
}

// All iterates the indices and elements of the list in order.
func (l List[T]) All() iter.Seq2[int, T] {
	return slices.All(l.s)
}

// Values iterates the elements of the list in order.
func (l List[T]) Values() iter.Seq[T] {
	return slices.Values(l.s)
}

// Slice returns a copy of the elements as a new slice, which the caller may
// modify. It returns nil for an empty list.
func (l List[T]) Slice() []T {
	if len(l.s) == 0 {
		return nil
	}
	return slices.Clone(l.s)
}
