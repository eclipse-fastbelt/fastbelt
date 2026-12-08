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
func (nt NodeTokens) FindKind(kind int) *Token {
	for _, token := range nt {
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

// isKeywordToken reports whether token is the given keyword.
// Synthetic tokens have no token type and never match.
func isKeywordToken(token *Token, keyword string) bool {
	return token != nil && token.Type != nil && token.Type.IsKeyword() && token.Image == keyword
}
