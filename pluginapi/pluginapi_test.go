// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package pluginapi

import (
	"testing"

	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/internal/artifacts/astinit"
	"typefox.dev/fastbelt/pluginapi/ast"
	"typefox.dev/fastbelt/pluginapi/tokens"
)

// fakeTokenType stands in for a token type; the embedded nil interface
// provides the sealed method set.
type fakeTokenType struct{ tokens.TokenType }

// fakeTokenDecl stands in for a token declaration, like fakeTokenType.
type fakeTokenDecl struct{ ast.TokenDecl }

func TestTokenDeclarationOfZeroArtifactsIsNil(t *testing.T) {
	require.Nil(t, BuildArtifacts{}.TokenDeclaration(&fakeTokenType{}))
}

func TestInitWiresSetTokenDeclarations(t *testing.T) {
	require.NotNil(t, astinit.SetTokenDeclarations)
	tt := &fakeTokenType{}
	decl := &fakeTokenDecl{}
	var artifacts BuildArtifacts
	astinit.SetTokenDeclarations(&artifacts, map[tokens.TokenType]ast.TokenDeclaration{tt: decl})
	require.Same(t, decl, artifacts.TokenDeclaration(tt))
	require.Nil(t, artifacts.TokenDeclaration(&fakeTokenType{}))
}
