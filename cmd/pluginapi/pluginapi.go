// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package pluginapi

import (
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/cmd/pluginapi/types"
	"typefox.dev/fastbelt/util/collections"
)

// Plugin produces additional output from the artifacts of a Fastbelt build.
// See the package documentation for when and how plugins are called.
type Plugin interface {
	// Name identifies the plugin in error messages.
	Name() string
	// Build runs the plugin. The artifacts are read-only and shared with
	// other plugins.
	Build(artifacts BuildArtifacts) error
}

// BuildArtifacts holds everything a Fastbelt build produced that plugins may
// use. It is read-only.
type BuildArtifacts interface {
	isBuildArtifacts()

	// InputDir returns the absolute path of the directory containing the .fb
	// grammar files.
	InputDir() string
	// OutputDir returns the absolute path of the directory the generated Go
	// files were written to. Plugins resolve relative output paths against
	// it.
	OutputDir() string
	// Package returns the Go package name of the generated code.
	Package() string
	// Languages returns the languages configured for the build, in
	// configured order. There is at least one.
	Languages() collections.List[Language]
	// TokenTypes returns the token types of the generated lexer, indexed by
	// their runtime token index: TokenTypes().At(i).Index() == i. Index 0 is
	// EOF.
	TokenTypes() collections.List[tokens.TokenType]
	// TokenModes returns the token modes the generated lexer runs, indexed by
	// their generated mode constant: TokenModes().At(i).Index() == i. See
	// [tokens.TokenMode] for how they relate to the declared modes. There is
	// at least one.
	TokenModes() collections.List[tokens.TokenMode]
	// Sources returns the .fb grammar files of the build, sorted by path.
	Sources() collections.List[ast.SourceFile]
	// Grammar returns the AST of the merged grammar of all Sources, after
	// infix expansion. See the [ast] package documentation.
	Grammar() ast.Grammar
	// Types returns the types of the interfaces declared in Grammar, in
	// declaration order (Types().At(i).Declaration() ==
	// Grammar().Interfaces().At(i)), which is also the order of the generated
	// Go interfaces.
	Types() collections.List[types.Type]
	// TokenDeclaration returns the declaration of a token type in Grammar:
	// the [ast.TokenDecl] of a regexp token type, the [ast.TokenGroup] of a
	// group (also a synthetic one), or the first [ast.TokenDecl] of a keyword
	// declared with token A: "a" (see [tokens.TokenType] for the order of
	// such declarations). It returns nil for EOF and for keywords without a
	// token declaration.
	//
	// For every declaration d, d.TokenType() links the other way; for
	// keywords with several declarations, only the first one is returned
	// here.
	TokenDeclaration(tt tokens.TokenType) ast.TokenDeclaration
}
