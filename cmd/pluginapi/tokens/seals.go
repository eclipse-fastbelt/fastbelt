// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package tokens

// The interfaces of this package are sealed: each has an unexported marker
// method, so that only types embedding the matching seal implement it. The
// seals are embedded by Fastbelt's implementations of the artifacts; they are
// not meant for use by plugins.

// TokenTypeSeal is embedded by the implementations of [TokenType]. It is not
// meant for use by plugins.
type TokenTypeSeal struct{}

func (TokenTypeSeal) isTokenType() {}

// TokenModeSeal is embedded by the implementations of [TokenMode]. It is not
// meant for use by plugins.
type TokenModeSeal struct{}

func (TokenModeSeal) isTokenMode() {}

// TokenModeMemberSeal is embedded by the implementations of
// [TokenModeMember]. It is not meant for use by plugins.
type TokenModeMemberSeal struct{}

func (TokenModeMemberSeal) isTokenModeMember() {}

// TokenCommandSeal is embedded by the implementations of [TokenCommand]. It
// is not meant for use by plugins.
type TokenCommandSeal struct{}

func (TokenCommandSeal) isTokenCommand() {}
