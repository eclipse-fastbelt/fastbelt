// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

// Package tokens describes the token types and token modes of a generated
// Fastbelt lexer, as handed to plugins via
// [typefox.dev/fastbelt/cmd/pluginapi.BuildArtifacts].
//
// It is the bottom layer of the plugin API and imports no other artifact
// package; the AST mirror in [typefox.dev/fastbelt/cmd/pluginapi/ast] links down
// to it and shares its [Modifier] and [CommandKind] constants.
//
// # Token types
//
// A [TokenType] stands for one runtime token index of the generated lexer:
// BuildArtifacts.TokenTypes().At(i).Index() == i, and the index equals the ID
// of the token type at runtime (core.TokenType.Id and the generated *_Idx
// constant).
// The indices are dense, with EOF at 0, then all keywords, all regexp tokens
// and all token groups. A [TokenType] describes what the lexer matches
// ([TokenType.Keyword], [TokenType.Regexp], or the [TokenType.Members] of a
// group) but carries no automata.
//
// # Token modes
//
// A [TokenMode] is one of the effective modes the generated lexer runs, which
// can differ from the modes declared in the grammar (see [TokenMode] for the
// rules). Its members are listed in lexer priority order, each with the
// [Modifier] and the [TokenCommand] effective in that mode. A command links
// to its target mode, so the modes form a graph that may contain cycles.
//
// The entry mode of each language is
// [typefox.dev/fastbelt/cmd/pluginapi.Language.EntryMode].
//
// # Read-only, sealed interfaces
//
// All artifacts of this package are interfaces with getters; lists are
// returned as read-only [typefox.dev/fastbelt/util/collections.List] values.
// The interfaces are sealed by an unexported marker method, which Fastbelt's
// implementations get by embedding the matching seal type, such as
// [TokenTypeSeal]. Plugins neither implement the interfaces nor use the
// seals. Implementations are always pointers, so the same artifact is always
// the same interface value: artifacts can be compared with == and used as
// map keys.
package tokens
