// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package atn

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	fastbelt "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/parser"
)

// BuildElementNames returns a map from token-consuming grammar elements to their name.
//
// The base name mirrors the generator's populateContextWithNode:
// prefix starts as the rule name and grows with each Assignment property on the path.
// Keyword -> prefix + KeywordName; token RuleCall -> prefix + token.Name().
// CrossRef delegates to its inner RuleCall so the key matches the generator's accessNames key.
//
// Elements sharing a base name are told apart by their neighbors, see [elementNamer.resolve].
func BuildElementNames(grammr grammar.Grammar) map[grammar.Element]string {
	namer := &elementNamer{}
	for _, rule := range grammr.Rules() {
		namer.collect(rule.Name(), rule.Body(), "", "")
	}
	for _, composite := range grammr.Composites() {
		namer.collect(composite.Name(), composite.Body(), "", "")
	}
	for _, infix := range grammr.InfixRules() {
		namer.collect(infix.Name(), infix.Body(), "", "")
	}
	return namer.resolve()
}

// namedElement is a token-consuming grammar element with its base name and
// the names of its neighbors in the rule, which are empty if there is none.
type namedElement struct {
	element  grammar.Element
	base     string
	previous string
	next     string
}

type elementNamer struct {
	elements []namedElement
}

// collect adds the token-consuming elements of node.
// previous and next are the names of the elements around node.
func (namer *elementNamer) collect(prefix string, node fastbelt.AstNode, previous, next string) {
	switch n := node.(type) {
	case grammar.Alternatives:
		for _, alt := range n.Alts() {
			namer.collect(prefix, alt, previous, next)
		}
	case grammar.Group:
		elements := n.Elements()
		for i, elem := range elements {
			elemPrevious, elemNext := previous, next
			for _, other := range slices.Backward(elements[:i]) {
				if _, isAction := other.(grammar.Action); !isAction {
					elemPrevious = neighborName(other, false)
					break
				}
			}
			for _, other := range elements[i+1:] {
				if _, isAction := other.(grammar.Action); !isAction {
					elemNext = neighborName(other, true)
					break
				}
			}
			namer.collect(prefix, elem, elemPrevious, elemNext)
		}
	case grammar.Keyword:
		namer.add(n, prefix+"_"+grammar.KeywordName(n), previous, next)
	case grammar.Assignment:
		if n.Value() != nil {
			childPrefix := prefix + "_" + n.Property().Text()
			namer.collect(childPrefix, n.Value(), previous, next)
		}
	case grammar.CrossRef:
		// CrossRef delegates to its inner RuleCall so the key matches what
		// generateCrossReferenceParser uses (crossRef.Rule()).
		namer.collect(prefix, n.Rule(), previous, next)
	case grammar.RuleCall:
		ruleRef := n.Rule().Ref(context.Background())
		if token, ok := ruleRef.(grammar.AbstractTokenRule); ok {
			// Covers plain token rules and token groups alike.
			namer.add(n, prefix+"_"+token.Name(), previous, next)
		}
	}
}

func (namer *elementNamer) add(element grammar.Element, base, previous, next string) {
	namer.elements = append(namer.elements, namedElement{element, base, previous, next})
}

// neighborName returns the name by which adjacent elements refer to node: the
// property of an assignment, the name of a keyword or of a called rule. A group
// is represented by its first or last element. Alternatives have no single name.
func neighborName(node grammar.Element, first bool) string {
	switch n := node.(type) {
	case grammar.Group:
		elements := slices.Clone(n.Elements())
		if !first {
			slices.Reverse(elements)
		}
		for _, elem := range elements {
			if _, isAction := elem.(grammar.Action); !isAction {
				return neighborName(elem, first)
			}
		}
	case grammar.Keyword:
		return grammar.KeywordName(n)
	case grammar.Assignment:
		return n.Property().Text()
	case grammar.RuleCall:
		return n.Rule().Text()
	}
	return ""
}

// resolve returns the final name of each element.
//
// An element with a unique base name just uses that. Otherwise, the name is
// extended by a neighbor which no other element with the same base name has:
//
//	Entry: "import" Path=ID "as" Alias=ID ("export" "as" Exported=ID)?;
//
// yields Entry_as_before_Alias and Entry_as_before_Exported. Code can refer to
// these names, see [fastbelt.NodeTokens.FindKind]. So when a rule changes, a name
// should rather disappear than silently move on to another element. This is
// also why elements that their neighbors don't tell apart are numbered
// including the total, e.g. Range_and_1of2: adding another one changes all of them.
func (namer *elementNamer) resolve() map[grammar.Element]string {
	groups := map[string][]namedElement{}
	for _, e := range namer.elements {
		groups[e.base] = append(groups[e.base], e)
	}

	result := make(map[grammar.Element]string, len(namer.elements))
	for base, group := range groups {
		if len(group) == 1 {
			result[group[0].element] = base
			continue
		}
		// A suffix that several elements could use is given to none of them.
		counts := map[string]int{}
		for _, e := range group {
			for _, suffix := range e.suffixes() {
				counts[suffix]++
			}
		}
		for i, e := range group {
			suffix := fmt.Sprintf("_%dof%d", i+1, len(group))
			for _, candidate := range e.suffixes() {
				if counts[candidate] == 1 {
					suffix = candidate
					break
				}
			}
			result[e.element] = base + suffix
		}
	}
	return result
}

// suffixes returns the possible name suffixes of e, the preferred one first.
// A keyword usually introduces what follows, other tokens follow their keyword.
func (e namedElement) suffixes() []string {
	var before, after, both []string
	if e.next != "" {
		before = []string{"_before_" + e.next}
	}
	if e.previous != "" {
		after = []string{"_after_" + e.previous}
	}
	if e.next != "" && e.previous != "" {
		both = []string{after[0] + before[0]}
	}
	if _, isKeyword := e.element.(grammar.Keyword); isKeyword {
		return slices.Concat(before, after, both)
	}
	return slices.Concat(after, before, both)
}

// BuildStateNameMap returns a slice of Go identifier constant names for every
// ATN state, indexed by state array index. Names follow the unified scheme:
//
//	Rule + Element [+ _Index]
//
// where Element is the grammar element name for token-consuming states, or the
// state-type role for structural states. The _Index suffix is appended only
// when two or more states share the same base name (omitted when unique).
// This is only expected for structural states, as [BuildElementNames] already
// gives each token-consuming element its own name.
func BuildStateNameMap(a *ATN, elementNames map[grammar.Element]string) []string {
	// First pass: compute base names for every state.
	bases := make([]string, len(a.States))
	for i, s := range a.States {
		bases[i] = stateBaseName(s, elementNames)
	}

	// Count occurrences of each base name.
	counts := make(map[string]int, len(bases))
	for _, b := range bases {
		counts[b]++
	}

	// Second pass: append _Index only for genuinely ambiguous bases.
	counters := make(map[string]int, len(bases))
	names := make([]string, len(a.States))
	for i, b := range bases {
		if counts[b] == 1 {
			names[i] = b
		} else {
			idx := counters[b]
			names[i] = b + "_" + strconv.Itoa(idx)
			counters[b]++
		}
	}
	return names
}

func stateBaseName(s *ATNState, elementNames map[grammar.Element]string) string {
	ruleName := ""
	if s.Rule != nil {
		ruleName = s.Rule.Name()
	}

	// Token-consuming state: use the property-style element name (already includes rule name).
	if s.ConsumedElement != nil {
		if name, ok := elementNames[s.ConsumedElement]; ok {
			return name
		}
	}

	// Fallback: rule name + state-type role.
	// Use double underscore to separate from token-consuming names
	return ruleName + "__" + atnStateRoleName(s.Type)
}

func atnStateRoleName(t parser.ATNStateType) string {
	switch t {
	case parser.ATNRuleStart:
		return "Start"
	case parser.ATNRuleStop:
		return "Stop"
	case parser.ATNBlockEnd:
		return "BlockEnd"
	case parser.ATNBasic:
		return "Basic"
	case parser.ATNLoopEntry:
		return "LoopEntry"
	case parser.ATNLoopBack:
		return "LoopBack"
	case parser.ATNLoopEnd:
		return "LoopEnd"
	default:
		return fmt.Sprintf("State%d", int(t))
	}
}
