// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package statemachine

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/test"
)

// TestNodeTokensFindKeyword checks that the keywords of a state, which have no
// dedicated accessor like NameToken(), can be found via Tokens().
func TestNodeTokensFindKeyword(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(lightSwitch).AssertNoErrors()

	states := test.FindAll[State](doc)
	require.Len(t, states, 2)
	state := states[0] // "state off ... end"
	tokens := state.Tokens()

	stateKeyword := tokens.FindKeyword("state")
	require.NotNil(t, stateKeyword)
	assert.Equal(t, "state", stateKeyword.Image)
	assert.EqualValues(t, strings.Index(lightSwitch, "state off"), stateKeyword.Range.Start)
	assert.Equal(t, State_state, stateKeyword.Kind)
	assert.Same(t, state, stateKeyword.Element)

	endKeyword := tokens.FindKeyword("end")
	require.NotNil(t, endKeyword)
	assert.Equal(t, "end", endKeyword.Image)
	assert.Equal(t, State_end, endKeyword.Kind)

	// The name is an ID token and no keyword, even though its image is a valid identifier.
	assert.Same(t, state.NameToken(), tokens[1])
	assert.Nil(t, tokens.FindKeyword("off"))

	// Keywords of other rules or nodes are not part of the state's tokens.
	assert.Nil(t, tokens.FindKeyword("statemachine"))
	assert.Nil(t, tokens.FindKeyword("=>"))

	assert.Len(t, slices.Collect(tokens.FindKeywords("state")), 1)
	assert.Len(t, slices.Collect(tokens.FindKeywords("{")), 1)
	assert.Empty(t, slices.Collect(tokens.FindKeywords("events")))
}

// TestNodeTokensFindKind checks that tokens of a state can be looked up via the
// generated kind constants, which identify the grammar element of each token.
func TestNodeTokensFindKind(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(lightSwitch).AssertNoErrors()

	states := test.FindAll[State](doc)
	require.Len(t, states, 2)
	state := states[0]
	tokens := state.Tokens()

	stateKeyword := tokens.FindKind(State_state)
	require.NotNil(t, stateKeyword)
	assert.Equal(t, "state", stateKeyword.Image)
	assert.Same(t, tokens.FindKeyword("state"), stateKeyword)

	// Works for tokens that are no keywords, too.
	assert.Same(t, state.NameToken(), tokens.FindKind(State_Name_ID))

	assert.Equal(t, "end", tokens.FindKind(State_end).Image)

	// Kinds of other rules are not part of the state's tokens.
	assert.Nil(t, tokens.FindKind(Statemachine_statemachine))
	assert.Nil(t, tokens.FindKind(-1))

	kinds := slices.Collect(tokens.FindKinds(State_end, State_state))
	require.Len(t, kinds, 2)
	assert.Same(t, stateKeyword, kinds[0], "tokens are returned in token order, not in argument order")
	assert.Equal(t, State_end, kinds[1].Kind)
	assert.Empty(t, slices.Collect(tokens.FindKinds()))
}
