// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"fmt"
	"slices"

	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/internal/grammar"
)

// LanguageConfig holds the configured values of one language of the build. It
// mirrors the fields of cmd.Language that make up a [pluginapi.Language], so
// this package does not have to import cmd.
type LanguageConfig struct {
	LanguageID string
	Entry      string
	Patterns   []string
}

// languages converts the configured languages into plugin artifacts, keeping
// their order. Patterns are copied. entryModes and entryRules are
// index-aligned to configs.
func languages(configs []LanguageConfig, entryModes []tokens.TokenMode, entryRules []ast.ParserRule) []pluginapi.Language {
	langs := make([]pluginapi.Language, len(configs))
	for i, config := range configs {
		langs[i] = &languageImpl{
			languageID: config.LanguageID,
			entry:      config.Entry,
			patterns:   slices.Clone(config.Patterns),
			entryMode:  entryModes[i],
			entryRule:  entryRules[i],
		}
	}
	return langs
}

// EntryRules returns the mirrors of the entry parser rules of the languages,
// index-aligned to entries. g and root are the grammar and its mirror, see
// [Grammar]; every entry must be one of g.Rules().
func EntryRules(g grammar.Grammar, root ast.Grammar, entries []grammar.ParserRule) ([]ast.ParserRule, error) {
	rules := make([]ast.ParserRule, len(entries))
	for i, entry := range entries {
		// root.Rules() is converted from g.Rules() in order.
		index := slices.Index(g.Rules(), entry)
		if index < 0 || index >= root.Rules().Len() {
			return nil, fmt.Errorf("entry rule %s is not a rule of the grammar", entry.Name())
		}
		rules[i] = root.Rules().At(index)
	}
	return rules, nil
}
