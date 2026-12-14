// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package pluginapi

import (
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/util/collections"
)

// Language is one of the languages configured for the build, see
// [BuildArtifacts.Languages].
type Language interface {
	isLanguage()

	// LanguageID returns the ID used for LSP documents of this language. It
	// is unique among the languages of a build.
	LanguageID() string
	// Entry returns the name of the parser rule the language is entered
	// with, as configured. It is unique among the languages of a build.
	Entry() string
	// Patterns returns the glob patterns matching documents of this language
	// on the file system, in configured order. It is empty if no patterns
	// are configured.
	Patterns() collections.List[string]
	// EntryMode returns the token mode the lexer starts in for documents of
	// this language. It is one of [BuildArtifacts.TokenModes].
	EntryMode() tokens.TokenMode
	// EntryRule returns the parser rule named by Entry. It is one of the
	// Rules of [BuildArtifacts.Grammar].
	EntryRule() ast.ParserRule
}
