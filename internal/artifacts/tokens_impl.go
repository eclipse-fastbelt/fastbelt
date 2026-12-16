// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/util/collections"
)

// Implementations of the interfaces in [tokens]. Links to other artifacts are
// stored as interface values, so that an absent link is a nil interface.

var (
	_ tokens.TokenType       = (*tokenTypeImpl)(nil)
	_ tokens.TokenMode       = (*tokenModeImpl)(nil)
	_ tokens.TokenModeMember = (*tokenModeMemberImpl)(nil)
	_ tokens.TokenCommand    = (*tokenCommandImpl)(nil)
)

type tokenTypeImpl struct {
	tokens.TokenTypeSeal
	index     int
	name      string
	aliases   []string
	kind      tokens.TokenKind
	keyword   string
	regexp    string
	members   []tokens.TokenType
	modifier  tokens.Modifier
	synthetic bool
}

func (t *tokenTypeImpl) Index() int                        { return t.index }
func (t *tokenTypeImpl) Name() string                      { return t.name }
func (t *tokenTypeImpl) Aliases() collections.List[string] { return collections.NewList(t.aliases) }
func (t *tokenTypeImpl) Kind() tokens.TokenKind            { return t.kind }
func (t *tokenTypeImpl) Keyword() string                   { return t.keyword }
func (t *tokenTypeImpl) Regexp() string                    { return t.regexp }
func (t *tokenTypeImpl) Members() collections.List[tokens.TokenType] {
	return collections.NewList(t.members)
}
func (t *tokenTypeImpl) Modifier() tokens.Modifier { return t.modifier }
func (t *tokenTypeImpl) Synthetic() bool           { return t.synthetic }

type tokenModeImpl struct {
	tokens.TokenModeSeal
	index     int
	name      string
	synthetic bool
	members   []tokens.TokenModeMember
}

func (m *tokenModeImpl) Index() int      { return m.index }
func (m *tokenModeImpl) Name() string    { return m.name }
func (m *tokenModeImpl) Synthetic() bool { return m.synthetic }
func (m *tokenModeImpl) Members() collections.List[tokens.TokenModeMember] {
	return collections.NewList(m.members)
}

type tokenModeMemberImpl struct {
	tokens.TokenModeMemberSeal
	tokenType tokens.TokenType
	modifier  tokens.Modifier
	command   tokens.TokenCommand
}

func (m *tokenModeMemberImpl) TokenType() tokens.TokenType  { return m.tokenType }
func (m *tokenModeMemberImpl) Modifier() tokens.Modifier    { return m.modifier }
func (m *tokenModeMemberImpl) Command() tokens.TokenCommand { return m.command }

type tokenCommandImpl struct {
	tokens.TokenCommandSeal
	kind   tokens.CommandKind
	target tokens.TokenMode
}

func (c *tokenCommandImpl) Kind() tokens.CommandKind { return c.kind }
func (c *tokenCommandImpl) Target() tokens.TokenMode { return c.target }
