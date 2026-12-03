// Copyright 2025 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package generator

import (
	"slices"

	core "typefox.dev/fastbelt"
	internalATN "typefox.dev/fastbelt/internal/atn"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/parser"
)

// parserATNData holds all ATN-derived maps shared across the three parser
// generators. Build it once with BuildParserATNData and pass it to each
// generator, so the ATN is only constructed once per generation run.
type parserATNData struct {
	followStateName   map[core.AstNode]string                   // grammar.RuleCall -> follow-state constant name
	decisionStateName map[core.AstNode]string                   // grammar.Element -> decision-state constant name
	elementStateNames map[grammar.Element]string                // token-consuming element -> ATN state constant name
	ruleStartName     map[core.AstNode]string                   // rule -> RuleStart state constant name (completion only)
	orAdaptive        map[core.AstNode]int                      // grammar.Alternatives -> ALL(*) decision index
	loopAdaptive      map[core.AstNode]int                      // grammar.Element -> ALL(*) decision index
	orDecision        map[grammar.Element]*internalATN.ATNState // grammar.Alternatives -> alternative-choice state
	loopDecision      map[grammar.Element]*internalATN.ATNState // grammar.Element -> cardinality-guard state
	tokenVarNames     []string                                  // ATN token id (TokenIndex) -> generated token var name
}

// BuildParserATNData builds the ATN and all derived name/decision maps used by
// the three parser generators. Call it once and pass the result to
// GenerateParser, GenerateCompletionParser, and GenerateParserLookahead.
// Returns nil when the ATN cannot be built (invalid grammar).
func BuildParserATNData(grammr grammar.Grammar, tokenTypes GenerateTokenTypesResult) *parserATNData {
	builtATN, _ := internalATN.CreateATN(grammr, tokenTypes.TokenTypeIds())
	if builtATN == nil {
		return nil
	}
	elementNames := internalATN.BuildElementNames(grammr)
	stateNames := internalATN.BuildStateNameMap(builtATN, elementNames)
	stateIdx := internalATN.BuildStateIndexMap(builtATN)
	orAdaptive, loopAdaptive := buildAdaptiveDecisionMaps(builtATN)
	return &parserATNData{
		followStateName:   buildFollowStateNameMap(builtATN, stateIdx, stateNames),
		decisionStateName: buildDecisionStateNameMap(builtATN, stateIdx, stateNames),
		elementStateNames: buildElementStateNameMap(builtATN, stateNames),
		ruleStartName:     buildRuleStartNameMap(builtATN, stateIdx, stateNames),
		orAdaptive:        orAdaptive,
		loopAdaptive:      loopAdaptive,
		orDecision:        builtATN.OrDecision,
		loopDecision:      builtATN.LoopDecision,
		tokenVarNames:     tokenTypes.TokenTypeVarNamesByTokenIndex(),
	}
}

// followState returns the ATN follow-state constant name for a rule call site,
// or "0" if the ATN was not built or the call site is not found.
func (d *parserATNData) followState(ruleCall core.AstNode) string {
	if d == nil {
		return "0"
	}
	if name, ok := d.followStateName[ruleCall]; ok {
		return name
	}
	return "0"
}

// elementStateName returns the ATN state constant name for a token-consuming
// element, used in AssignToken calls. Returns "" when the ATN is unavailable.
func (d *parserATNData) elementStateName(el grammar.Element) string {
	if d == nil {
		return ""
	}
	return d.elementStateNames[el]
}

// ruleStart returns the ATN RuleStart state constant name for a rule, or "0"
// when the ATN is unavailable.
func (d *parserATNData) ruleStart(rule core.AstNode) string {
	if d == nil {
		return "0"
	}
	if name, ok := d.ruleStartName[rule]; ok {
		return name
	}
	return "0"
}

// buildFollowStateNameMap maps each grammar.RuleCall to the constant name of
// the ATN follow state for that call site.
func buildFollowStateNameMap(builtATN *internalATN.ATN, stateIdx map[*internalATN.ATNState]int, stateNames []string) map[core.AstNode]string {
	result := make(map[core.AstNode]string)
	for _, state := range builtATN.States {
		if state.RuleCallEntry == nil {
			continue
		}
		for _, t := range state.Transitions {
			if rt, ok := t.(*internalATN.RuleTransition); ok {
				result[state.RuleCallEntry] = stateNames[stateIdx[rt.FollowState]]
				break
			}
		}
	}
	return result
}

// buildDecisionStateNameMap maps each grammar.Element to the constant name of
// its ATN decision state.
func buildDecisionStateNameMap(builtATN *internalATN.ATN, stateIdx map[*internalATN.ATNState]int, stateNames []string) map[core.AstNode]string {
	result := make(map[core.AstNode]string, len(builtATN.DecisionMap))
	for _, state := range builtATN.DecisionMap {
		if state.Production != nil {
			result[state.Production] = stateNames[stateIdx[state]]
		}
	}
	return result
}

// buildAdaptiveDecisionMaps decides, per decision in the built ATN, whether to
// emit ALL(*) prediction (AdaptivePredict) instead of the static LL(1) Lookahead.
// The static fast path is kept wherever a single token already disambiguates;
// everything else routes through the ATN predictor.
//
//   - Alternative choices ("or" decisions) use adaptive prediction unless LL(1)
//     uniquely separates the alternatives. Decisions whose transition count does
//     not match the alternative count are excluded (e.g. `(a|b)?` has a skip
//     edge that pollutes the state) - those keep the static path.
//   - Cardinality guards (enter-vs-exit) use adaptive prediction when the enter
//     and exit FIRST sets overlap, i.e. a single token cannot decide. The exit
//     set is the loop's full FOLLOW, crossing rule-stop boundaries so the guard
//     is correct even when the loop sits at the end of its rule.
func buildAdaptiveDecisionMaps(a *internalATN.ATN) (orMap, loopMap map[core.AstNode]int) {
	orMap = map[core.AstNode]int{}
	for el, ds := range a.OrDecision {
		alts, ok := el.(grammar.Alternatives)
		if !ok || len(alts.Alts()) < 2 {
			continue
		}
		if len(ds.Transitions) != len(alts.Alts()) {
			continue // skip edge present (e.g. `(a|b)?`) - not a clean 1:1 mapping
		}
		if ll1UniqueDecision(ds) {
			continue
		}
		orMap[el] = ds.Decision
	}
	// Build callers so loopNeedsAdaptive can compute a loop's true (cross-rule)
	// FOLLOW set. A loop at the end of its rule depends on the enclosing context,
	// which a static intra-rule lookahead cannot see.
	callers := map[grammar.AbstractRuleWithBody][]*internalATN.ATNState{}
	for _, state := range a.States {
		for _, t := range state.Transitions {
			if rt, ok := t.(*internalATN.RuleTransition); ok {
				callers[rt.Rule] = append(callers[rt.Rule], rt.FollowState)
			}
		}
	}
	loopMap = map[core.AstNode]int{}
	for el, ds := range a.LoopDecision {
		if loopNeedsAdaptive(ds, callers) {
			loopMap[el] = ds.Decision
		}
	}
	return orMap, loopMap
}

// ll1UniqueDecision reports whether a single token uniquely identifies each
// outgoing transition of a decision state (the LL(1) fast-path condition for an
// "or" decision). It holds when the per-transition FIRST sets are pairwise
// disjoint, so one lookahead token always selects exactly one alternative.
func ll1UniqueDecision(ds *internalATN.ATNState) bool {
	seen := map[int]bool{}
	for _, t := range ds.Transitions {
		for id := range firstSetFromATNState(t.Target()) {
			if seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}

// loopNeedsAdaptive reports whether a cardinality guard requires adaptive
// prediction. It does when the enter set (tokens that continue the loop) and
// the exit FOLLOW set (tokens that can appear after the loop) overlap - meaning
// a single lookahead token cannot decide. Only clean two-transition states
// (enter at [0], exit at [1]) are considered.
func loopNeedsAdaptive(ds *internalATN.ATNState, callers map[grammar.AbstractRuleWithBody][]*internalATN.ATNState) bool {
	if len(ds.Transitions) != 2 {
		return false
	}
	enter := firstSetFromATNState(ds.Transitions[0].Target())
	exit := followAwareFirstSet(ds.Transitions[1].Target(), callers)
	for id := range enter {
		if exit[id] {
			return true
		}
	}
	return false
}

// firstSetFromATNState returns the set of token-type IDs reachable first from
// state, following epsilon and rule (descend into callee) edges but not crossing
// rule-stop boundaries.
func firstSetFromATNState(state *internalATN.ATNState) map[int]bool {
	result := map[int]bool{}
	visited := map[*internalATN.ATNState]bool{}
	queue := []*internalATN.ATNState{state}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == nil || visited[cur] {
			continue
		}
		visited[cur] = true
		for _, t := range cur.Transitions {
			switch tt := t.(type) {
			case *internalATN.AtomTransition:
				result[tt.TokenTypeId] = true
			case *internalATN.EpsilonTransition:
				queue = append(queue, tt.Target())
			case *internalATN.RuleTransition:
				queue = append(queue, tt.Target())
			}
		}
	}
	return result
}

// followAwareFirstSet extends firstSetFromATNState with cross-rule FOLLOW: when
// the traversal reaches a rule-stop state it continues into the follow states of
// every caller of that rule (callers), so the result includes tokens that can
// appear after the current rule returns. The shared visited set guards against
// infinite recursion through recursive or transitive follows.
func followAwareFirstSet(state *internalATN.ATNState, callers map[grammar.AbstractRuleWithBody][]*internalATN.ATNState) map[int]bool {
	result := map[int]bool{}
	visited := map[*internalATN.ATNState]bool{}
	queue := []*internalATN.ATNState{state}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == nil || visited[cur] {
			continue
		}
		visited[cur] = true
		if cur.Type == parser.ATNRuleStop {
			// Fell off the end of cur.Rule: continue into every caller's follow.
			queue = append(queue, callers[cur.Rule]...)
			continue
		}
		for _, t := range cur.Transitions {
			switch tt := t.(type) {
			case *internalATN.AtomTransition:
				result[tt.TokenTypeId] = true
			case *internalATN.EpsilonTransition:
				queue = append(queue, tt.Target())
			case *internalATN.RuleTransition:
				queue = append(queue, tt.Target())
			}
		}
	}
	return result
}

// buildRuleStartNameMap maps each parser/composite rule to the constant name of
// its ATN RuleStart state. Used in completion mode for EnterRule calls.
func buildRuleStartNameMap(builtATN *internalATN.ATN, stateIdx map[*internalATN.ATNState]int, stateNames []string) map[core.AstNode]string {
	result := make(map[core.AstNode]string, len(builtATN.RuleToStartState))
	for rule, state := range builtATN.RuleToStartState {
		result[rule] = stateNames[stateIdx[state]]
	}
	return result
}

// buildElementStateNameMap maps token-consuming grammar elements to their ATN
// state constant name. Used in AssignToken calls to identify which grammar
// position produced the token.
func buildElementStateNameMap(builtATN *internalATN.ATN, stateNames []string) map[grammar.Element]string {
	result := make(map[grammar.Element]string)
	for i, s := range builtATN.States {
		if s.ConsumedElement != nil {
			result[s.ConsumedElement] = stateNames[i]
		}
	}
	return result
}

// firstSetOption converts the FIRST set reachable from state into a lookahead
// option: one single-token path per discriminating token type, ordered by ATN
// token id for deterministic output. Token-group ids are emitted as-is and
// expanded to leaf ids later by generateLL1Lookahead.
func (d *parserATNData) firstSetOption(state *internalATN.ATNState) []string {
	first := firstSetFromATNState(state)
	ids := []int{}
	for id := range first {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	option := []string{}
	for _, id := range ids {
		option = append(option, d.tokenVarNames[id])
	}
	return option
}
