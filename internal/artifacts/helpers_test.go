// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// requireNilInterface asserts that v is a nil interface. Unlike require.Nil,
// it fails for an interface holding a nil pointer, which an artifact getter
// must never return.
func requireNilInterface(t *testing.T, v any, msgAndArgs ...any) {
	t.Helper()
	require.True(t, v == nil, append([]any{"expected a nil interface, got %#v", v}, msgAndArgs...)...)
}

// requireSameElements asserts that actual holds the same artifacts as
// expected, by identity, in any order.
func requireSameElements[T comparable](t *testing.T, expected, actual []T, msgAndArgs ...any) {
	t.Helper()
	require.Len(t, actual, len(expected), msgAndArgs...)
	for _, e := range expected {
		require.True(t, slices.Contains(actual, e), append([]any{"missing %#v", e}, msgAndArgs...)...)
	}
}
