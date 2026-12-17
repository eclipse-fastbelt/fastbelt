// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package atn

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/test"
)

const elementNamesInterface = `
interface Entry {
	Path string
	Alias string
	Exported string
	Kind string
	Items []string
	Flag bool
}
`

// elementNames returns the names of all token-consuming elements of the rules.
func elementNames(t *testing.T, rules string) []string {
	t.Helper()
	doc := test.New(t, grammar.CreateServices()).Parse(GrammarTemplate(elementNamesInterface + rules)).AssertNoErrors()
	return slices.Collect(maps.Values(BuildElementNames(doc.Root().(grammar.Grammar))))
}

func TestBuildElementNames(t *testing.T) {
	cases := []struct {
		name  string
		rules string
		want  []string
	}{
		{
			"unique names have no suffix",
			`Entry: "import" Path=ID;`,
			[]string{"Entry_import", "Entry_Path_ID"},
		},
		{
			"keywords prefer the next element",
			`Entry: Path=ID "as" Alias=ID "as" Exported=ID;`,
			[]string{"Entry_Path_ID", "Entry_as_before_Alias", "Entry_Alias_ID", "Entry_as_before_Exported", "Entry_Exported_ID"},
		},
		{
			"other tokens prefer the previous element",
			`Entry: "items" Items+=ID ("," Items+=ID)* "end";`,
			[]string{"Entry_items", "Entry_Items_ID_after_items", "Entry_Comma", "Entry_Items_ID_after_Comma", "Entry_end"},
		},
		{
			"the other side is used if the preferred one is the same",
			`Entry: Path=ID "!" ";" Alias=ID "!" ";";`,
			[]string{"Entry_Path_ID", "Entry_Exclamation_after_Path", "Entry_Semicolon_before_Alias", "Entry_Alias_ID", "Entry_Exclamation_after_Alias", "Entry_Semicolon_2of2"},
		},
		{
			"both sides are used if only their combination is unique",
			`Entry: "a" "x" "b" | "a" "x" "c" | "d" "x" "b" | "d" "x" "c";`,
			[]string{
				"Entry_a_1of2", "Entry_x_after_a_before_b", "Entry_b_1of2",
				"Entry_a_2of2", "Entry_x_after_a_before_c", "Entry_c_1of2",
				"Entry_d_1of2", "Entry_x_after_d_before_b", "Entry_b_2of2",
				"Entry_d_2of2", "Entry_x_after_d_before_c", "Entry_c_2of2",
			},
		},
		{
			"same neighbors are numbered including the total",
			`Entry: "in" Path=ID "and" Alias=ID | "not-in" Path=ID "and" Alias=ID;`,
			[]string{
				"Entry_in", "Entry_Path_ID_after_in", "Entry_and_1of2", "Entry_Alias_ID_1of2",
				"Entry_notDashin", "Entry_Path_ID_after_notDashin", "Entry_and_2of2", "Entry_Alias_ID_2of2",
			},
		},
		{
			"alternatives are no neighbor, their members share the outer ones",
			`Entry: "(" (Path=ID | Alias=ID) ")" "(" Kind=("(" | ID) ")";`,
			[]string{
				"Entry_LeftParen_1of2", "Entry_Path_ID", "Entry_Alias_ID", "Entry_RightParen_before_LeftParen",
				"Entry_LeftParen_before_Kind", "Entry_Kind_LeftParen", "Entry_Kind_ID", "Entry_RightParen_after_Kind",
			},
		},
		{
			"rules do not affect each other",
			`Entry: "as" Path=ID; Other returns Entry: "as" Path=ID;`,
			[]string{"Entry_as", "Entry_Path_ID", "Other_as", "Other_Path_ID"},
		},
		{
			"composite rules",
			`composite Name: ID ("." ID)*;`,
			[]string{"Name_ID_before_Dot", "Name_Dot", "Name_ID_after_Dot"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.ElementsMatch(t, c.want, elementNames(t, c.rules))
		})
	}
}

// TestBuildElementNamesAfterRuleChange checks that a name does not silently move
// on to another element when an element with the same base name is added in front.
func TestBuildElementNamesAfterRuleChange(t *testing.T) {
	t.Run("different neighbors keep their names", func(t *testing.T) {
		before := elementNames(t, `Entry: "import" Path=ID "as" Alias=ID ("export" "as" Exported=ID)?;`)
		after := elementNames(t, `Entry: "import" ("type" "as" Kind=ID)? Path=ID "as" Alias=ID ("export" "as" Exported=ID)?;`)
		require.Contains(t, before, "Entry_as_before_Exported")
		assert.Subset(t, after, before)
		assert.Contains(t, after, "Entry_as_before_Kind")
	})

	t.Run("numbered names disappear", func(t *testing.T) {
		before := elementNames(t, `Entry: "a" "," "b" | "a" "," "b";`)
		after := elementNames(t, `Entry: "a" "," "b" | "a" "," "b" | "a" "," "b";`)
		require.Contains(t, before, "Entry_Comma_2of2")
		for _, name := range before {
			assert.NotContains(t, after, name)
		}
	})
}
