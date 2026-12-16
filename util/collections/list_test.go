// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package collections

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestList_ZeroValueIsEmpty(t *testing.T) {
	var l List[string]
	assert.Equal(t, 0, l.Len())
	assert.Empty(t, slices.Collect(l.Values()))
	for range l.All() {
		t.Fatal("All must not yield for an empty list")
	}
	assert.Nil(t, l.Slice())
}

func TestList_NewListOfEmptySliceIsEmpty(t *testing.T) {
	l := NewList([]int{})
	assert.Equal(t, 0, l.Len())
	assert.Nil(t, l.Slice())
}

func TestList_LenAndAt(t *testing.T) {
	l := NewList([]string{"a", "b", "c"})
	require.Equal(t, 3, l.Len())
	assert.Equal(t, "a", l.At(0))
	assert.Equal(t, "b", l.At(1))
	assert.Equal(t, "c", l.At(2))
}

func TestList_AtOutOfRangePanics(t *testing.T) {
	l := NewList([]int{1})
	assert.Panics(t, func() { l.At(1) })
	assert.Panics(t, func() { l.At(-1) })
	var empty List[int]
	assert.Panics(t, func() { empty.At(0) })
}

func TestList_AllYieldsIndicesAndValuesInOrder(t *testing.T) {
	l := NewList([]string{"a", "b", "c"})
	var indices []int
	var values []string
	for i, v := range l.All() {
		indices = append(indices, i)
		values = append(values, v)
	}
	assert.Equal(t, []int{0, 1, 2}, indices)
	assert.Equal(t, []string{"a", "b", "c"}, values)
}

func TestList_ValuesYieldsInOrder(t *testing.T) {
	l := NewList([]int{3, 1, 2})
	assert.Equal(t, []int{3, 1, 2}, slices.Collect(l.Values()))
}

func TestList_IterationStopsOnBreak(t *testing.T) {
	l := NewList([]int{1, 2, 3})
	var values []int
	for v := range l.Values() {
		values = append(values, v)
		if v == 2 {
			break
		}
	}
	assert.Equal(t, []int{1, 2}, values)

	var indices []int
	for i := range l.All() {
		indices = append(indices, i)
		if i == 0 {
			break
		}
	}
	assert.Equal(t, []int{0}, indices)
}

func TestList_SliceIsACopy(t *testing.T) {
	l := NewList([]int{1, 2, 3})
	s := l.Slice()
	require.Equal(t, []int{1, 2, 3}, s)
	s[0] = 42
	assert.Equal(t, 1, l.At(0))
	_ = append(s, 4)
	assert.Equal(t, 3, l.Len())
}

func TestList_SliceDoesNotShareCapacity(t *testing.T) {
	backing := make([]int, 2, 10)
	l := NewList(backing)
	s := l.Slice()
	_ = append(s, 99)
	assert.Equal(t, 0, backing[:3][2], "appending to Slice() must not write into the wrapped array")
}
