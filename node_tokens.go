// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package fastbelt

import (
	"iter"
	"slices"
)

// NodeTokens is the list of tokens directly associated with an AST node.
//
// Besides the usual slice operations, it provides methods to look up
// individual tokens, e.g. keywords which have no dedicated accessor.
//
// The tokens of a parsed node are in source order. The tokens of child nodes,
// including the values of composite rules, belong to these nodes and are not included.
type NodeTokens []*Token

// FindKeyword returns the first token that is the given keyword, or nil if there is none.
//
// Tokens of other types, such as identifiers, never match even if their image is equal.
func (nt NodeTokens) FindKeyword(keyword string) *Token {
	for _, token := range nt {
		if isKeywordToken(token, keyword) {
			return token
		}
	}
	return nil
}

// FindLastKeyword returns the last token that is the given keyword, or nil if there is none.
//
// Combined with [NodeTokens.Before], it finds the closest keyword in front of a position:
//
//	comma := node.Tokens().Before(name.Range.Start).FindLastKeyword(",")
func (nt NodeTokens) FindLastKeyword(keyword string) *Token {
	for _, token := range slices.Backward(nt) {
		if isKeywordToken(token, keyword) {
			return token
		}
	}
	return nil
}

// FindKeywords creates an iterator over all tokens that are the given keyword, in token order.
func (nt NodeTokens) FindKeywords(keyword string) iter.Seq[*Token] {
	return func(yield func(*Token) bool) {
		for _, token := range nt {
			if isKeywordToken(token, keyword) && !yield(token) {
				return
			}
		}
	}
}

// FindKind returns the first token with the given [Token.Kind], or nil if there is none.
//
// Unlike [NodeTokens.FindKeyword], it distinguishes between several occurrences
// of the same keyword in a rule and also finds tokens that are no keywords.
//
// The kinds are generated as constants named after the rule and the token, e.g. State_end.
// If a token occurs more than once in a rule, a neighboring element is added to the name,
// e.g. Entry_as_before_Alias, or its number if the neighbors are the same, e.g. Range_and_1of2.
func (nt NodeTokens) FindKind(kind int) *Token {
	for _, token := range nt {
		if token != nil && token.Kind == kind {
			return token
		}
	}
	return nil
}

// FindLastKind returns the last token with the given [Token.Kind], or nil if there is none.
func (nt NodeTokens) FindLastKind(kind int) *Token {
	for _, token := range slices.Backward(nt) {
		if token != nil && token.Kind == kind {
			return token
		}
	}
	return nil
}

// FindKinds creates an iterator over all tokens with one of the given [Token.Kind] values, in token order.
func (nt NodeTokens) FindKinds(kinds ...int) iter.Seq[*Token] {
	return func(yield func(*Token) bool) {
		for _, token := range nt {
			if token != nil && slices.Contains(kinds, token.Kind) && !yield(token) {
				return
			}
		}
	}
}

// FindType returns the first token of the given token type, or nil if there is none.
//
// If tokenType is a token group, the tokens of all its members match.
func (nt NodeTokens) FindType(tokenType *TokenType) *Token {
	for _, token := range nt {
		if isTokenOfType(token, tokenType) {
			return token
		}
	}
	return nil
}

// FindTypes creates an iterator over all tokens of one of the given token types, in token order.
//
// If a token type is a token group, the tokens of all its members match.
func (nt NodeTokens) FindTypes(tokenTypes ...*TokenType) iter.Seq[*Token] {
	return func(yield func(*Token) bool) {
		for _, token := range nt {
			matches := slices.ContainsFunc(tokenTypes, func(tokenType *TokenType) bool {
				return isTokenOfType(token, tokenType)
			})
			if matches && !yield(token) {
				return
			}
		}
	}
}

// Before returns the leading tokens that end at or before the given byte offset.
//
// It expects the tokens to be in source order. The result shares its tokens with nt.
func (nt NodeTokens) Before(offset int32) NodeTokens {
	for i, token := range nt {
		if token != nil && token.Range.End > offset {
			return nt[:i:i]
		}
	}
	return nt[:len(nt):len(nt)]
}

// After returns the tokens from the first one that starts at or after the given byte offset.
//
// It expects the tokens to be in source order. The result shares its tokens with nt.
// For example, the token following a colon is the first one of
//
//	node.Tokens().After(colon.Range.End)
func (nt NodeTokens) After(offset int32) NodeTokens {
	for i, token := range nt {
		if token != nil && token.Range.Start >= offset {
			return nt[i:len(nt):len(nt)]
		}
	}
	return nil
}

// isTokenOfType reports whether token has the given type or a type of the given token group.
// Synthetic tokens have no token type and never match.
func isTokenOfType(token *Token, tokenType *TokenType) bool {
	return token != nil && token.Type != nil && tokenType != nil && tokenType.Matches(token.Type)
}

// isKeywordToken reports whether token is the given keyword.
// Synthetic tokens have no token type and never match.
func isKeywordToken(token *Token, keyword string) bool {
	return token != nil && token.Type != nil && token.Type.IsKeyword() && token.Image == keyword
}
