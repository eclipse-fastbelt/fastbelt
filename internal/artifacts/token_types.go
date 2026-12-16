// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"fmt"

	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/internal/generator"
	"typefox.dev/fastbelt/internal/grammar"
)

// TokenTypes converts the token types computed by
// [generator.GenerateTokenTypes] into plugin artifacts, indexed by their
// runtime token index. g must be the grammar the result was computed from,
// after [grammar.ExpandInfixRules].
//
// It fails if the result does not assign every index from 0 to the highest
// one, which would be a bug in the generator.
func TokenTypes(g grammar.Grammar, result generator.GenerateTokenTypesResult) ([]tokens.TokenType, error) {
	tts := make([]*tokenTypeImpl, result.TokenIndexCount())
	tts[0] = &tokenTypeImpl{index: 0, name: "EOF", kind: tokens.KindEOF}

	for _, keyword := range result.Keywords.Keywords {
		index, ok := result.KeywordTokenIndex(keyword)
		if !ok {
			return nil, fmt.Errorf("keyword %s has no token index", keyword.Value())
		}
		value := grammar.KeywordValue(keyword)
		tts[index] = &tokenTypeImpl{index: index, name: value, kind: tokens.KindKeyword, keyword: value}
	}

	// Token declarations with keyword content share the keyword's index. The
	// first declaration becomes the primary name, see [tokens.TokenType].
	declaredKeywords := map[int]bool{}
	for _, decl := range result.TokenDecls.All {
		index, ok := result.TokenDeclTokenIndex(decl)
		if !ok {
			return nil, fmt.Errorf("token %s has no token index", decl.Name())
		}
		switch content := decl.Content().(type) {
		case grammar.KeywordTokenContent:
			tt := tts[index]
			if tt == nil {
				return nil, fmt.Errorf("token %s shares index %d with an unknown keyword", decl.Name(), index)
			}
			if declaredKeywords[index] {
				tt.aliases = append(tt.aliases, decl.Name())
			} else {
				declaredKeywords[index] = true
				tt.aliases = []string{tt.name}
				tt.name = decl.Name()
			}
			if tt.modifier == tokens.ModifierNone {
				tt.modifier = tokens.Modifier(decl.Modifier())
			}
		case grammar.RegexpTokenContent:
			tts[index] = &tokenTypeImpl{
				index:    index,
				name:     decl.Name(),
				kind:     tokens.KindRegexp,
				regexp:   grammar.RegexpValue(content.Regexp()),
				modifier: tokens.Modifier(decl.Modifier()),
			}
		}
	}

	// Infix expansion appends its operator groups to the grammar's top-level
	// groups and fails if the name is taken there.
	synthetic := map[string]bool{}
	for _, rule := range g.InfixRules() {
		synthetic[grammar.InfixOperatorGroupName(rule)] = true
	}
	isSynthetic := func(group grammar.TokenGroup) bool {
		_, topLevel := group.Container().(grammar.Grammar)
		return topLevel && synthetic[group.Name()]
	}
	groups := result.TokenGroups.All
	for _, group := range groups {
		index, ok := result.TokenGroupTokenIndex(group)
		if !ok {
			return nil, fmt.Errorf("token group %s has no token index", group.Name())
		}
		tts[index] = &tokenTypeImpl{
			index:     index,
			name:      group.Name(),
			kind:      tokens.KindGroup,
			synthetic: isSynthetic(group),
		}
	}

	for index, tt := range tts {
		if tt == nil {
			return nil, fmt.Errorf("token index %d is not assigned to a token type", index)
		}
	}

	// Members are linked once every group exists, since a group may contain
	// groups declared after it.
	for _, group := range groups {
		index, _ := result.TokenGroupTokenIndex(group)
		memberIndices := result.DirectTokenGroupMemberIndices(group)
		members := make([]tokens.TokenType, len(memberIndices))
		for i, memberIndex := range memberIndices {
			members[i] = tts[memberIndex]
		}
		tts[index].members = members
	}

	converted := make([]tokens.TokenType, len(tts))
	for i, tt := range tts {
		converted[i] = tt
	}
	return converted, nil
}
