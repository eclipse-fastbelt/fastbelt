// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/cmd/pluginapi/types"
	"typefox.dev/fastbelt/util/collections"
)

// Implementations of the interfaces in [pluginapi]. Links to other artifacts
// are stored as interface values, so that an absent link is a nil interface.

var (
	_ pluginapi.BuildArtifacts = (*buildArtifactsImpl)(nil)
	_ pluginapi.Language       = (*languageImpl)(nil)
)

type buildArtifactsImpl struct {
	pluginapi.BuildArtifactsSeal
	inputDir          string
	outputDir         string
	pkg               string
	languages         []pluginapi.Language
	tokenTypes        []tokens.TokenType
	tokenModes        []tokens.TokenMode
	sources           []ast.SourceFile
	grammar           ast.Grammar
	types             []types.Type
	tokenDeclarations map[tokens.TokenType]ast.TokenDeclaration
}

func (a *buildArtifactsImpl) InputDir() string  { return a.inputDir }
func (a *buildArtifactsImpl) OutputDir() string { return a.outputDir }
func (a *buildArtifactsImpl) Package() string   { return a.pkg }
func (a *buildArtifactsImpl) Languages() collections.List[pluginapi.Language] {
	return collections.NewList(a.languages)
}
func (a *buildArtifactsImpl) TokenTypes() collections.List[tokens.TokenType] {
	return collections.NewList(a.tokenTypes)
}
func (a *buildArtifactsImpl) TokenModes() collections.List[tokens.TokenMode] {
	return collections.NewList(a.tokenModes)
}
func (a *buildArtifactsImpl) Sources() collections.List[ast.SourceFile] {
	return collections.NewList(a.sources)
}
func (a *buildArtifactsImpl) Grammar() ast.Grammar { return a.grammar }
func (a *buildArtifactsImpl) Types() collections.List[types.Type] {
	return collections.NewList(a.types)
}

// TokenDeclaration implements [pluginapi.BuildArtifacts.TokenDeclaration]. A
// missing key yields the zero value, a nil interface.
func (a *buildArtifactsImpl) TokenDeclaration(tt tokens.TokenType) ast.TokenDeclaration {
	return a.tokenDeclarations[tt]
}

type languageImpl struct {
	pluginapi.LanguageSeal
	languageID string
	entry      string
	patterns   []string
	entryMode  tokens.TokenMode
	entryRule  ast.ParserRule
}

func (l *languageImpl) LanguageID() string                 { return l.languageID }
func (l *languageImpl) Entry() string                      { return l.entry }
func (l *languageImpl) Patterns() collections.List[string] { return collections.NewList(l.patterns) }
func (l *languageImpl) EntryMode() tokens.TokenMode        { return l.entryMode }
func (l *languageImpl) EntryRule() ast.ParserRule          { return l.entryRule }
