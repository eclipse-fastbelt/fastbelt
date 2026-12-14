// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"testing"

	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/internal/grammar"
)

func TestEntryRules(t *testing.T) {
	c := grammarOf(t, elementsGrammar)
	byName := map[string]grammar.ParserRule{}
	for _, r := range c.g.Rules() {
		byName[r.Name()] = r
	}
	model, leaf := byName["Model"], byName["Leaf"]
	rules, err := EntryRules(c.g, c.root, []grammar.ParserRule{leaf, model})
	require.NoError(t, err)
	require.Equal(t, []ast.ParserRule{rule(t, c.root, "Leaf"), rule(t, c.root, "Model")}, rules)

	_, err = EntryRules(c.g, c.root, []grammar.ParserRule{grammar.NewParserRule()})
	require.ErrorContains(t, err, "is not a rule of the grammar")
}
