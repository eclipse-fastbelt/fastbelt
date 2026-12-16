// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"testing"

	"github.com/stretchr/testify/require"
	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/internal/generator"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/test"
)

// artifactsOf builds the artifacts of a single-file grammar the way the build
// does, for the given languages.
func artifactsOf(t *testing.T, text string, langs ...LanguageConfig) pluginapi.BuildArtifacts {
	t.Helper()
	doc := test.New(t, grammar.CreateServices()).Parse(text).AssertNoErrors()
	g := doc.Document.Root.(grammar.Grammar)
	source := NewSourceFile("/in/test.fb", text)
	nodeSources := map[core.AstNode]ast.SourceFile{}
	for node := range core.AllNodes(g) {
		nodeSources[node] = source
	}
	require.NoError(t, grammar.ExpandInfixRules(g))
	entries := make([]grammar.ParserRule, len(langs))
	for i, lang := range langs {
		for _, r := range g.Rules() {
			if r.Name() == lang.Entry {
				entries[i] = r
			}
		}
		require.NotNil(t, entries[i], "entry rule %s", lang.Entry)
	}
	artifacts, err := Build(BuildInput{
		InputDir:    "/in",
		OutputDir:   "/out",
		Package:     "test",
		Languages:   langs,
		Grammar:     g,
		TokenTypes:  generator.GenerateTokenTypes(g),
		EntryRules:  entries,
		EntryModes:  make([]string, len(langs)),
		NodeSources: nodeSources,
		Sources:     []ast.SourceFile{source},
	})
	require.NoError(t, err)
	return artifacts
}

const buildGrammar = `
	grammar Build
	interface Greeting { Name string }
	interface Farewell { Name string }
	entry Greeting: "hello" Name=ID
	entry Farewell: "goodbye" Name=ID
	token ID: /[a-z]+/
	hidden token WS: /\s+/
`

func TestBuildArtifactsPaths(t *testing.T) {
	a := artifactsOf(t, buildGrammar, LanguageConfig{LanguageID: "greeting", Entry: "Greeting"})
	require.Equal(t, "/in", a.InputDir())
	require.Equal(t, "/out", a.OutputDir())
	require.Equal(t, "test", a.Package())
}

func TestBuildArtifactsLanguages(t *testing.T) {
	a := artifactsOf(t, buildGrammar,
		LanguageConfig{LanguageID: "farewell", Entry: "Farewell", Patterns: []string{"*.bye", "*.ciao"}},
		LanguageConfig{LanguageID: "greeting", Entry: "Greeting"},
	)
	require.Equal(t, 2, a.Languages().Len())
	farewell, greeting := a.Languages().At(0), a.Languages().At(1)
	require.Equal(t, "farewell", farewell.LanguageID())
	require.Equal(t, "Farewell", farewell.Entry())
	require.Equal(t, []string{"*.bye", "*.ciao"}, farewell.Patterns().Slice())
	require.Equal(t, "greeting", greeting.LanguageID())
	require.Zero(t, greeting.Patterns().Len())

	// Several languages without declared modes get one synthetic mode each.
	for i, lang := range a.Languages().All() {
		require.Same(t, a.TokenModes().At(i), lang.EntryMode(), lang.LanguageID())
		require.Equal(t, lang.Entry(), lang.EntryMode().Name())
		require.Equal(t, lang.Entry(), lang.EntryRule().Name())
		require.Same(t, lang.EntryRule(), named(t, a.Grammar().Rules(), lang.Entry(), ast.ParserRule.Name))
	}
}

func TestBuildArtifactsCopiesPatterns(t *testing.T) {
	config := LanguageConfig{LanguageID: "greeting", Entry: "Greeting", Patterns: []string{"*.hello"}}
	a := artifactsOf(t, buildGrammar, config)
	config.Patterns[0] = "*.changed"
	require.Equal(t, []string{"*.hello"}, a.Languages().At(0).Patterns().Slice())
}

func TestBuildArtifactsLinksTheArtifacts(t *testing.T) {
	a := artifactsOf(t, buildGrammar, LanguageConfig{LanguageID: "greeting", Entry: "Greeting"})
	require.Equal(t, []string{"EOF", "hello", "goodbye", "ID", "WS"}, names(a.TokenTypes().Slice()))
	for i, tt := range a.TokenTypes().All() {
		require.Equal(t, i, tt.Index())
	}
	for i, mode := range a.TokenModes().All() {
		require.Equal(t, i, mode.Index())
	}
	require.Equal(t, 1, a.Sources().Len())
	require.Equal(t, "/in/test.fb", a.Sources().At(0).Path())
	require.Same(t, a.Sources().At(0), a.Grammar().Location().Source)
	require.Equal(t, a.Grammar().Interfaces().Len(), a.Types().Len())
	for i, typ := range a.Types().All() {
		require.Same(t, a.Grammar().Interfaces().At(i), typ.Declaration())
	}
}

func TestBuildArtifactsTokenDeclaration(t *testing.T) {
	a := artifactsOf(t, buildGrammar, LanguageConfig{LanguageID: "greeting", Entry: "Greeting"})
	id := byName(t, a.TokenTypes().Slice(), "ID")
	require.Same(t, a.Grammar().Terminals().At(0), a.TokenDeclaration(id))
	requireNilInterface(t, a.TokenDeclaration(a.TokenTypes().At(0)), "EOF")
	requireNilInterface(t, a.TokenDeclaration(byName(t, a.TokenTypes().Slice(), "hello")), "keyword")
	requireNilInterface(t, a.TokenDeclaration(nil), "nil")
}

func TestBuildArtifactsRejectsMismatchedLanguages(t *testing.T) {
	_, err := Build(BuildInput{Languages: []LanguageConfig{{LanguageID: "a", Entry: "A"}}})
	require.ErrorContains(t, err, "entry rules")
}
