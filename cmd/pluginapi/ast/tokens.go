// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package ast

import (
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/util/collections"
)

// AbstractTokenRule is a rule producing a token type: a [TokenDecl] or
// [TokenGroup].
type AbstractTokenRule interface {
	AbstractRule
	isAbstractTokenRule()

	// TokenType returns the token type the rule produces.
	TokenType() tokens.TokenType
}

// TokenDeclaration is the declaration of a token type: a [TokenDecl] or
// [TokenGroup]. See
// [typefox.dev/fastbelt/cmd/pluginapi.BuildArtifacts] for the lookup from a
// token type.
type TokenDeclaration interface {
	Node
	isTokenDeclaration()

	// TokenType returns the token type the declaration produces.
	TokenType() tokens.TokenType
}

// TokenDecl is a token declaration: Modifier token Name: Content Command.
// It appears at the top level ([Grammar.Terminals]) or inside a token mode
// ([TokenDeclUsage]).
//
// Its TokenType is the token type the declaration produces. A declaration
// with keyword content (token A: "a") shares the token type of its keyword,
// see [tokens.TokenType].
type TokenDecl interface {
	AbstractTokenRule
	TokenDeclaration
	isTokenDecl()

	// Modifier returns the declared modifier, if any.
	Modifier() tokens.Modifier
	Content() TokenContent
	// Command returns the declared mode command, or nil if there is none.
	Command() TokenCommand
}

// TokenContent is the content of a [TokenDecl]: a [RegexpTokenContent] or
// [KeywordTokenContent].
type TokenContent interface {
	Node
	isTokenContent()
}

// RegexpTokenContent is a regexp token content such as /[a-z]+/.
type RegexpTokenContent interface {
	TokenContent
	isRegexpTokenContent()

	// Regexp returns the regexp source without the surrounding slashes, like
	// [tokens.TokenType.Regexp].
	Regexp() string
}

// KeywordTokenContent is a keyword token content such as "a".
type KeywordTokenContent interface {
	TokenContent
	isKeywordTokenContent()

	Keyword() Keyword
}

// Keyword is a keyword literal such as "a", in a rule body or a token
// declaration. Its Cardinality is [CardinalityOne] outside of rule bodies.
type Keyword interface {
	Assignable
	isKeyword()

	// Value returns the keyword without quotes, like
	// [tokens.TokenType.Keyword].
	Value() string
	// TokenType returns the token type matching the keyword. Keywords with
	// the same value share one token type.
	TokenType() tokens.TokenType
	// Synthetic reports whether the keyword was created by infix expansion
	// (an operator in the synthetic operator group of an infix rule). Its
	// location is the one of the operator it was copied from.
	Synthetic() bool
}

// TokenCommand is a mode command of a token: -> push(Mode), -> pop or
// -> mode(Mode).
type TokenCommand interface {
	Node
	isTokenCommand()

	Type() tokens.CommandKind
	// Mode returns the target mode, or nil if there is none (pop).
	Mode() TokenMode
}

// TokenGroup is a token group: token group Name { ... }. It appears at the top
// level ([Grammar.TokenGroups]) or inside a token mode ([TokenGroupUsage]).
// Its TokenType is the token type the group produces.
type TokenGroup interface {
	AbstractTokenRule
	TokenDeclaration
	isTokenGroup()

	// TokenRefs returns the referenced token declarations and token groups.
	TokenRefs() collections.List[AbstractTokenRule]
	// Keywords returns the keyword members.
	Keywords() collections.List[Keyword]
	// KeywordSelectors returns the regexps of the keywords /.../ members,
	// without the surrounding slashes.
	KeywordSelectors() collections.List[string]
	// Synthetic reports whether the group is the operator group of an infix
	// rule, created by infix expansion. Its location is the one of the infix
	// rule.
	Synthetic() bool
}

// TokenMode is a token mode declaration: token mode Name { ... }.
type TokenMode interface {
	Node
	isTokenMode()

	Name() string
	Members() collections.List[TokenModeMember]
}

// TokenModeMember is a member of a [TokenMode]: a [TokenDeclUsage],
// [TokenGroupUsage], [TokenUsage], [KeywordUsage] or [KeywordSelector].
type TokenModeMember interface {
	Node
	isTokenModeMember()
}

// TokenDeclUsage is a token declaration inside a token mode.
type TokenDeclUsage interface {
	TokenModeMember
	isTokenDeclUsage()

	Declaration() TokenDecl
}

// TokenGroupUsage is a token group declaration inside a token mode.
type TokenGroupUsage interface {
	TokenModeMember
	isTokenGroupUsage()

	Group() TokenGroup
}

// TokenUsage is a reference to a token declaration or token group inside a
// token mode, optionally overriding its modifier and command.
type TokenUsage interface {
	TokenModeMember
	isTokenUsage()

	Modifier() tokens.Modifier
	TokenRef() AbstractTokenRule
	// Command returns the mode command, or nil if there is none.
	Command() TokenCommand
}

// KeywordUsage is a keyword inside a token mode, optionally with a modifier
// and command.
type KeywordUsage interface {
	TokenModeMember
	isKeywordUsage()

	Modifier() tokens.Modifier
	Keyword() Keyword
	// Command returns the mode command, or nil if there is none.
	Command() TokenCommand
}

// KeywordSelector is a keywords /.../ member of a token mode.
type KeywordSelector interface {
	TokenModeMember
	isKeywordSelector()

	// Selector returns the regexp without the surrounding slashes.
	Selector() string
}
