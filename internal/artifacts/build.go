// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"errors"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/internal/generator"
	"typefox.dev/fastbelt/internal/grammar"
)

// BuildInput holds what [Build] converts into the artifacts of a build.
type BuildInput struct {
	// InputDir and OutputDir are the absolute input and output directories,
	// Package the Go package name of the generated code.
	InputDir, OutputDir, Package string
	// Languages are the configured languages.
	Languages []LanguageConfig
	// Grammar is the merged grammar after [grammar.ExpandInfixRules], and
	// TokenTypes its token types as computed by
	// [generator.GenerateTokenTypes].
	Grammar    grammar.Grammar
	TokenTypes generator.GenerateTokenTypesResult
	// EntryRules and EntryModes are the entry rules and entry mode names the
	// lexer was generated from, index-aligned to Languages.
	EntryRules []grammar.ParserRule
	EntryModes []string
	// NodeSources maps every parsed node to its source file, see [Grammar].
	NodeSources map[core.AstNode]ast.SourceFile
	// Sources are the source files, sorted by path.
	Sources []ast.SourceFile
}

// Build converts the result of a generation into the artifacts handed to
// plugins.
func Build(in BuildInput) (pluginapi.BuildArtifacts, error) {
	if len(in.EntryRules) != len(in.Languages) || len(in.EntryModes) != len(in.Languages) {
		return nil, errors.New("entry rules and entry modes must be aligned to the languages")
	}
	tts, err := TokenTypes(in.Grammar, in.TokenTypes)
	if err != nil {
		return nil, err
	}
	modes, entryModes, err := TokenModes(in.Grammar, in.EntryRules, in.EntryModes, in.TokenTypes, tts)
	if err != nil {
		return nil, err
	}
	root, decls, err := Grammar(in.Grammar, in.NodeSources, in.TokenTypes, tts)
	if err != nil {
		return nil, err
	}
	declaredTypes, err := Types(in.Grammar, root)
	if err != nil {
		return nil, err
	}
	entryRules, err := EntryRules(in.Grammar, root, in.EntryRules)
	if err != nil {
		return nil, err
	}
	return &buildArtifactsImpl{
		inputDir:          in.InputDir,
		outputDir:         in.OutputDir,
		pkg:               in.Package,
		languages:         languages(in.Languages, entryModes, entryRules),
		tokenTypes:        tts,
		tokenModes:        modes,
		sources:           in.Sources,
		grammar:           root,
		types:             declaredTypes,
		tokenDeclarations: decls,
	}, nil
}
