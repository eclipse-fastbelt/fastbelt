// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package plugintest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/cmd"
	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/plugintest"
)

const greetingGrammar = `
	grammar Greetings
	interface Greeting { Name string }
	entry Greeting: "hello" Name=ID
	token ID: /[a-z]+/
	hidden token WS: /\s+/
`

func TestBuildReturnsArtifactsOfTheGrammar(t *testing.T) {
	a := plugintest.Build(t, map[string]string{"greetings.fb": greetingGrammar})

	require.Equal(t, "generated", a.Package())
	require.Equal(t, 1, a.Languages().Len())
	lang := a.Languages().At(0)
	require.Equal(t, "greeting", lang.LanguageID())
	require.Equal(t, "Greeting", lang.Entry())
	require.Equal(t, "Greeting", lang.EntryRule().Name())

	var keywords []string
	for tt := range a.TokenTypes().Values() {
		keywords = append(keywords, tt.Name())
	}
	require.Contains(t, keywords, "hello")
	require.Equal(t, 1, a.Grammar().Rules().Len())
	require.Equal(t, filepath.Join(a.InputDir(), "greetings.fb"), a.Sources().At(0).Path())
}

func TestBuildWritesTheGeneratedFiles(t *testing.T) {
	a := plugintest.Build(t, map[string]string{"greetings.fb": greetingGrammar})
	require.NotEqual(t, a.InputDir(), a.OutputDir())
	require.FileExists(t, filepath.Join(a.OutputDir(), "lexer_gen.go"))
	require.FileExists(t, filepath.Join(a.OutputDir(), "types_gen.go"))
	require.NoFileExists(t, filepath.Join(a.OutputDir(), "greetings.fb"))
}

func TestBuildMergesFilesAndUsesTheGivenLanguages(t *testing.T) {
	a := plugintest.Build(t, map[string]string{
		"a.fb": "grammar Multi\ninterface Greeting { Name string }\nentry Greeting: \"hello\" Name=ID\ntoken ID: /[a-z]+/\nhidden token WS: /\\s+/\n",
		"b.fb": "grammar Multi\ninterface Farewell { Name string }\nentry Farewell: \"goodbye\" Name=ID\n",
	},
		cmd.Language{Entry: "Farewell", LanguageID: "farewell", Patterns: []string{"*.bye"}},
		cmd.Language{Entry: "Greeting", LanguageID: "greeting"},
	)
	require.Equal(t, 2, a.Sources().Len())
	require.Equal(t, 2, a.Languages().Len())
	require.Equal(t, "farewell", a.Languages().At(0).LanguageID())
	require.Equal(t, []string{"*.bye"}, a.Languages().At(0).Patterns().Slice())
	require.Equal(t, "greeting", a.Languages().At(1).LanguageID())
}

// fakeTB records a fatal failure instead of failing the test. Like
// testing.T, it stops the calling goroutine on Fatal.
type fakeTB struct {
	testing.TB
	real  *testing.T
	fatal string
}

func (f *fakeTB) Helper()         {}
func (f *fakeTB) TempDir() string { return f.real.TempDir() }
func (f *fakeTB) Fatalf(format string, args ...any) {
	f.fatal = fmt.Sprintf(format, args...)
	runtime.Goexit()
}
func (f *fakeTB) Fatal(args ...any) {
	f.fatal = fmt.Sprint(args...)
	runtime.Goexit()
}

// buildFailure runs plugintest.Build with a fake testing.TB and returns the
// fatal message, or fails if the build succeeded.
func buildFailure(t *testing.T, files map[string]string, languages ...cmd.Language) string {
	t.Helper()
	fake := &fakeTB{real: t}
	var artifacts pluginapi.BuildArtifacts
	done := make(chan struct{})
	go func() {
		defer close(done)
		artifacts = plugintest.Build(fake, files, languages...)
	}()
	<-done
	require.Nil(t, artifacts, "the build must not return artifacts")
	require.NotEmpty(t, fake.fatal, "the build must fail the test")
	return fake.fatal
}

func TestBuildFailsTheTestOnAnInvalidGrammar(t *testing.T) {
	msg := buildFailure(t, map[string]string{"broken.fb": "grammar Broken\nentry Greeting: \"hello\" Name=Unknown\n"})
	require.Contains(t, msg, "plugintest")
}

func TestBuildRequiresLanguagesForSeveralEntryRules(t *testing.T) {
	msg := buildFailure(t, map[string]string{"multi.fb": `
		grammar Multi
		interface A { Name string }
		interface B { Name string }
		entry A: "a" Name=ID
		entry B: "b" Name=ID
		token ID: /[a-z]+/
	`})
	require.Contains(t, msg, "A, B")
	require.Contains(t, msg, "languages")
}

func TestBuildRejectsFileNamesWithDirectories(t *testing.T) {
	msg := buildFailure(t, map[string]string{filepath.Join("sub", "a.fb"): greetingGrammar})
	require.Contains(t, msg, "sub")
}

func TestBuildDoesNotTouchTheWorkingDirectory(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)
	before, err := os.ReadDir(wd)
	require.NoError(t, err)
	plugintest.Build(t, map[string]string{"greetings.fb": greetingGrammar})
	after, err := os.ReadDir(wd)
	require.NoError(t, err)
	require.Equal(t, len(before), len(after))
}
