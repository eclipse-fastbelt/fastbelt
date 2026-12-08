// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package fastbelt

import (
	"slices"
	"testing"
)

func TestNodeTokensFindKeyword(t *testing.T) {
	keywordState := NewTokenType(1, "state", "state", TokenKindKeyword, nil, []rune{'s'})
	keywordComma := NewTokenType(2, ",", ",", TokenKindKeyword, nil, []rune{','})
	tokenID := NewTokenType(3, "ID", "ID", TokenKindToken, nil, nil)

	stateToken := &Token{Type: keywordState, Image: "state"}
	nameToken := &Token{Type: tokenID, Image: "state"} // an identifier which looks like the keyword
	comma1 := &Token{Type: keywordComma, Image: ","}
	comma2 := &Token{Type: keywordComma, Image: ","}
	synthetic := NewSyntheticToken("state", nil) // has no token type

	tokens := NodeTokens{stateToken, nameToken, comma1, synthetic, comma2}

	cases := []struct {
		name     string
		tokens   NodeTokens
		keyword  string
		wantOne  *Token
		wantMany []*Token
	}{
		{"single match", tokens, "state", stateToken, []*Token{stateToken}},
		{"first of multiple matches", tokens, ",", comma1, []*Token{comma1, comma2}},
		{"unknown keyword", tokens, "end", nil, nil},
		{"empty keyword", tokens, "", nil, nil},
		{"empty tokens", NodeTokens{}, "state", nil, nil},
		{"nil tokens", nil, "state", nil, nil},
		{"nil token in list", NodeTokens{nil, stateToken}, "state", stateToken, []*Token{stateToken}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.tokens.FindKeyword(c.keyword); got != c.wantOne {
				t.Errorf("FindKeyword(%q) = %v, want %v", c.keyword, got, c.wantOne)
			}

			got := slices.Collect(c.tokens.FindKeywords(c.keyword))
			if len(got) != len(c.wantMany) {
				t.Fatalf("FindKeywords(%q) returned %d tokens, want %d", c.keyword, len(got), len(c.wantMany))
			}
			for i := range got {
				if got[i] != c.wantMany[i] {
					t.Errorf("FindKeywords(%q)[%d] = %v, want %v", c.keyword, i, got[i], c.wantMany[i])
				}
			}
		})
	}
}

func TestNodeTokensFindKind(t *testing.T) {
	const (
		kindA = 10
		kindB = 11
		kindC = 12
	)
	a1 := &Token{Image: "a1", Kind: kindA}
	b := &Token{Image: "b", Kind: kindB}
	a2 := &Token{Image: "a2", Kind: kindA}
	synthetic := NewSyntheticToken("a1", nil) // has kind -1

	tokens := NodeTokens{a1, b, nil, synthetic, a2}

	cases := []struct {
		name     string
		tokens   NodeTokens
		kinds    []int
		wantOne  *Token // expected result of FindKind(kinds[0])
		wantMany []*Token
	}{
		{"single match", tokens, []int{kindB}, b, []*Token{b}},
		{"first of multiple matches", tokens, []int{kindA}, a1, []*Token{a1, a2}},
		{"several kinds keep token order", tokens, []int{kindB, kindA}, b, []*Token{a1, b, a2}},
		{"unknown kind", tokens, []int{kindC}, nil, nil},
		{"synthetic kind", tokens, []int{-1}, synthetic, []*Token{synthetic}},
		{"no kinds", tokens, nil, nil, nil},
		{"empty tokens", NodeTokens{}, []int{kindA}, nil, nil},
		{"nil tokens", nil, []int{kindA}, nil, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if len(c.kinds) > 0 {
				if got := c.tokens.FindKind(c.kinds[0]); got != c.wantOne {
					t.Errorf("FindKind(%d) = %v, want %v", c.kinds[0], got, c.wantOne)
				}
			}
			got := slices.Collect(c.tokens.FindKinds(c.kinds...))
			if !slices.Equal(got, c.wantMany) {
				t.Errorf("FindKinds(%v) = %v, want %v", c.kinds, got, c.wantMany)
			}
		})
	}
}

func TestAstNodeBaseTokens(t *testing.T) {
	var nilNode *AstNodeBase
	if got := nilNode.Tokens().FindKeyword("state"); got != nil {
		t.Errorf("FindKeyword on nil node = %v, want nil", got)
	}

	keyword := NewTokenType(1, "state", "state", TokenKindKeyword, nil, []rune{'s'})
	node := &AstNodeBase{}
	AssignToken(node, &Token{Type: keyword, Image: "state"}, 0)
	if got := node.Tokens().FindKeyword("state"); got == nil || got.Image != "state" {
		t.Errorf("FindKeyword on node with token = %v, want the state token", got)
	}
}
