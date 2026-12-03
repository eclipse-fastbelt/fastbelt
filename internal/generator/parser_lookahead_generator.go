// Copyright 2025 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package generator

import (
	"slices"
	"strconv"
	"strings"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/util/codegen"
)

type LookaheadValue struct {
	name   string
	lookup LL1Decision
}

// GenerateParserLookahead emits parser_lookahead_gen.go - the <Grammar>ParserLookahead
// service. The service exposes one method per lookahead/prediction decision the
// generated parser performs, so the prediction strategy can be swapped out (e.g.
// for semantic or context-sensitive prediction) without touching the parser.
//
// The default implementation delegates each decision to the same primitive the
// inline parser uses: static LL(1) (Lookahead) for decisions a single token
// disambiguates, ALL(*) (AdaptivePredict) for the rest. Because the generated
// file shares a package with parser_gen.go, it reuses the lookahead tables and
// ATN-decision indices defined there.
func GenerateParserLookahead(grammr grammar.Grammar, packageName string, tokenTypes GenerateTokenTypesResult, atnData *parserATNData) string {
	context := newParserGeneratorContext(grammr, atnData, false)
	methods := generateLookaheadMethods(context)

	interfaceName := grammr.Name() + "ParserLookahead"
	defaultName := "Default" + interfaceName

	signature := func(m lookaheadMethod) string {
		if m.isOr {
			return m.name + "(state *parser.ParserState) (int, *parser.PredictionFailure)"
		}
		return m.name + "(state *parser.ParserState) bool"
	}

	// core is needed only when at least one static LL(1) table is emitted.
	needsCoreImport := false
	for _, m := range methods {
		if m.table != nil {
			needsCoreImport = true
			break
		}
	}

	// Build the maps once; generateLL1Lookahead needs them per table.
	varNameToId := buildVarNameToId(tokenTypes)
	varNameToName := buildVarNameToName(tokenTypes)
	groupMembers := buildGroupVarNameToMembers(grammr, tokenTypes.Keywords)

	node := NewRootNode()
	node.AppendLine("package ", packageName)
	node.AppendLine()
	node.AppendLine("import (")
	node.Indent(func(n codegen.Node) {
		if needsCoreImport {
			n.AppendLine("core \"typefox.dev/fastbelt\"")
		}
		n.AppendLine("\"typefox.dev/fastbelt/parser\"")
	})
	node.AppendLine(")")
	node.AppendLine()

	// Generate named constants for every ALL(*) decision index
	hasAdaptive := false
	for _, m := range methods {
		if m.adaptiveIdx != nil {
			hasAdaptive = true
			break
		}
	}
	if hasAdaptive {
		node.AppendLine("const (")
		node.Indent(func(n codegen.Node) {
			for _, m := range methods {
				if m.adaptiveIdx != nil {
					n.AppendLine(decisionConstName(m.name), " = ", strconv.Itoa(*m.adaptiveIdx))
				}
			}
		})
		node.AppendLine(")")
		node.AppendLine()
	}

	// Static LL(1) lookup tables, one per decision that uses the static path.
	for _, m := range methods {
		if m.table != nil {
			generateLL1Lookahead(node, m.name, *m.table, varNameToId, varNameToName, groupMembers)
			node.AppendLine()
		}
	}

	node.AppendLine("// ", interfaceName, " abstracts every lookahead/prediction decision performed by")
	node.AppendLine("// the generated parser. Each method corresponds to a single decision point;")
	node.AppendLine("// implementations may override individual decisions while delegating the rest")
	node.AppendLine("// to ", defaultName, ".")
	node.AppendLine("type ", interfaceName, " interface {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("parser.ParserLookahead").AppendLine()
		for _, m := range methods {
			n.AppendLine(signature(m))
		}
	})
	node.AppendLine("}")
	node.AppendLine()

	node.AppendLine("// ", defaultName, " resolves every decision with the parser state's built-in")
	node.AppendLine("// static LL(1) and adaptive ALL(*) prediction.")
	node.AppendLine("type ", defaultName, " struct {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("parser.DefaultParserLookahead")
	})
	node.AppendLine("}")
	node.AppendLine()
	node.AppendLine("func New", defaultName, "() ", interfaceName, " {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("return &", defaultName, "{}")
	})
	node.AppendLine("}")
	node.AppendLine()

	for _, m := range methods {
		node.AppendLine("func (l *", defaultName, ") ", signature(m), " {")
		node.Indent(func(n codegen.Node) {
			for _, line := range m.body {
				n.AppendLine(line)
			}
		})
		node.AppendLine("}")
		node.AppendLine()
	}

	return FormatIfPossible(node.String())
}

// lookaheadMethod represents one decision point in the generated service.
// OR decisions (alternative selection) return both the chosen alternative
// and a failure descriptor; guard decisions (cardinality enter/continue)
// return a bool. table is the static LL(1) table to emit as a package var,
// or nil when the decision uses adaptive prediction or a direct keyword check.
type lookaheadMethod struct {
	name        string
	body        []string
	isOr        bool
	table       *LL1Decision
	adaptiveIdx *int
}

func generateLookaheadMethods(context *ParserGeneratorContext) []lookaheadMethod {
	methods := make([]lookaheadMethod, 0, len(context.orLookaheads)+len(context.lookaheads))

	for alts, lv := range context.orLookaheads {
		m := lookaheadMethod{name: lv.name, isOr: true}
		if idx, ok := context.atnData.orAdaptive[alts]; ok {
			idx := idx
			m.adaptiveIdx = &idx
			m.body = []string{"return state.AdaptivePredict(" + decisionConstName(m.name) + ", l.PredictionMode())"}
		} else {
			table := lv.lookup
			m.table = &table
			m.body = []string{"return state.Lookahead(" + lv.name + ")"}
		}
		methods = append(methods, m)
	}

	// Token-group var names need the membership-aware Matches check; single
	// token types (keywords, terminals) can use a direct identity comparison.
	groupNames := make(map[string]bool)
	for _, tg := range context.grammar.TokenGroups() {
		groupNames[GeneratedTokenName(tg)] = true
	}
	for _, tm := range context.grammar.TokenModes() {
		for _, member := range tm.Members() {
			if tgu, ok := member.(grammar.TokenGroupUsage); ok {
				groupNames[GeneratedTokenName(tgu.Group())] = true
			}
		}
	}

	for el, lv := range context.lookaheads {
		// The adaptive decision map is keyed by the assignable value for
		// assignments (what the ATN actually sees), not the Assignment wrapper.
		adaptiveKey := el
		if assignment, ok := el.(grammar.Assignment); ok {
			adaptiveKey = assignment.Value()
		}
		m := lookaheadMethod{name: lv.name, isOr: false}
		if idx, ok := context.atnData.loopAdaptive[adaptiveKey]; ok {
			// Complex, non-LL(1) decision that requires adaptive prediction
			idx := idx
			m.adaptiveIdx = &idx
			m.body = []string{
				"prediction, _ := state.AdaptivePredict(" + decisionConstName(m.name) + ", l.PredictionMode())",
				"return prediction == 0",
			}
		} else if token, ok := singleTokenGuard(lv.lookup); ok {
			// The guard is a true/false decision whose FIRST set is a single token
			// type, so a one-token check decides it - skip the lookup table entirely.
			// This is an optimization that applies to cardinality guards ONLY.
			if groupNames[token] {
				// Call Matches on token groups, will internally check all member types
				// using a bitset lookup.
				m.body = []string{"return " + token + ".Matches(state.LA(1).Type)"}
			} else {
				// Keyword or simple token type - direct comparison is the fastest way
				m.body = []string{"return state.LA(1).Type == " + token}
			}
		} else {
			// Requires a full lookup table, since multiple token types are involved in the decision
			table := lv.lookup
			m.table = &table
			m.body = []string{
				"prediction, _ := state.Lookahead(" + lv.name + ")",
				"return prediction == 0",
			}
		}
		methods = append(methods, m)
	}

	slices.SortFunc(methods, func(a, b lookaheadMethod) int {
		return strings.Compare(a.name, b.name)
	})
	return methods
}

// singleTokenGuard reports whether a cardinality guard's LL(1) table reduces to
// exactly one token type and, if so, returns its generated var name. A guard
// table always holds a single option (the enter FIRST set); when that option
// names just one token type, a one-token check fully decides the guard and the
// lookup table can be skipped.
func singleTokenGuard(lookup LL1Decision) (string, bool) {
	if len(lookup) == 1 && len(lookup[0]) == 1 {
		return lookup[0][0], true
	}
	return "", false
}

func decisionConstName(methodName string) string {
	return "Decision" + methodName
}

// lookaheadDecl is one prediction decision discovered while walking the grammar,
// before its final (collision-free) name is assigned.
type lookaheadDecl struct {
	node   core.AstNode
	isOr   bool
	base   string
	lookup LL1Decision
}

func populateContext(context *ParserGeneratorContext) {
	var decls []lookaheadDecl
	for _, rule := range context.grammar.Rules() {
		decls = collectLookaheadDecls(context, decls, rule.Name(), rule.Body())
	}
	for _, composite := range context.grammar.Composites() {
		decls = collectLookaheadDecls(context, decls, composite.Name(), composite.Body())
	}
	for _, infix := range context.grammar.InfixRules() {
		decls = collectLookaheadDecls(context, decls, infix.Name(), infix.Body())
	}

	// Names are derived structurally from the rule/property path plus the kind of
	// decision (e.g. ObjAlternatives, QualifiedNameLoop). A numeric suffix is
	// appended only when two decisions share a base name, mirroring the ATN
	// state-name scheme.
	counts := make(map[string]int, len(decls))
	for _, d := range decls {
		counts[d.base]++
	}
	seen := make(map[string]int, len(decls))
	for _, d := range decls {
		name := d.base
		if counts[d.base] > 1 {
			name = d.base + "_" + strconv.Itoa(seen[d.base])
			seen[d.base]++
		}
		if d.isOr {
			context.orLookaheads[d.node] = LookaheadValue{name: name, lookup: d.lookup}
		} else {
			context.lookaheads[d.node] = LookaheadValue{name: name, lookup: d.lookup}
		}
	}
}

// cardinalityWord names a cardinality guard by what it does.
func cardinalityWord(cardinality string) string {
	if cardinality == CardinalityOptional {
		return "Optional"
	}
	return "Loop"
}

func collectLookaheadDecls(context *ParserGeneratorContext, decls []lookaheadDecl, prefix string, node core.AstNode) []lookaheadDecl {
	// guard declares the cardinality guard of an optional or repeated element.
	guard := func(el grammar.Element, name string) {
		if el.Cardinality() != CardinalityOne {
			decls = append(decls, lookaheadDecl{node: el, base: prefix + name + cardinalityWord(el.Cardinality()), lookup: ll1DecisionOpt(context.atnData, el)})
		}
	}
	switch n := node.(type) {
	case grammar.Alternatives:
		if len(n.Alts()) > 1 {
			decls = append(decls, lookaheadDecl{node: n, isOr: true, base: prefix + "Alternatives", lookup: ll1DecisionOr(context.atnData, n)})
		}
		// When the OR lookahead can drive both entry/continuation and alternative
		// selection, skip the separate guard variable entirely - the OR switch's
		// default case serves as the exit.
		if !context.canCombineAlternatives(n) {
			guard(n, "")
		}
		for _, alt := range n.Alts() {
			decls = collectLookaheadDecls(context, decls, prefix, alt)
		}
	case grammar.Group:
		guard(n, "")
		for _, element := range n.Elements() {
			decls = collectLookaheadDecls(context, decls, prefix, element)
		}
	case grammar.Keyword:
		guard(n, grammar.KeywordName(n))
	case grammar.Assignment:
		// Skip the guard variable when the value is a combinable Alternatives:
		// the OR lookahead alone will drive both entry and selection.
		alts, valueIsAlts := n.Value().(grammar.Alternatives)
		if !valueIsAlts || !context.canCombineAltsWithLoop(alts) {
			guard(n, n.Property().Text())
		}
		decls = collectLookaheadDecls(context, decls, prefix+n.Property().Text(), n.Value())
	case grammar.CrossRef:
		decls = collectLookaheadDecls(context, decls, prefix, n.Rule())
	case grammar.RuleCall:
		guard(n, "")
	}
	return decls
}

type LL1Decision [][]string

// ll1DecisionOr builds the LL(1) lookahead table for an alternatives
// decision from the ATN. Each outgoing transition of the alternative-choice
// state corresponds to one alternative (in order); its FIRST set becomes the
// lookahead option. Decisions that a single token cannot disambiguate are
// routed to adaptive prediction (ALL(*)) instead, so a one-token FIRST set is
// always sufficient here.
func ll1DecisionOr(atnData *parserATNData, element grammar.Alternatives) LL1Decision {
	if atnData == nil {
		return nil
	}
	ds := atnData.orDecision[element]
	if ds == nil {
		return nil
	}
	lookahead := make(LL1Decision, 0, len(ds.Transitions))
	for _, t := range ds.Transitions {
		lookahead = append(lookahead, atnData.firstSetOption(t.Target()))
	}
	return lookahead
}

func buildVarNameToId(tokenTypes GenerateTokenTypesResult) map[string]int {
	varNameToId := make(map[string]int, len(tokenTypes.TokenTypes.All))
	for _, tokenType := range tokenTypes.TokenTypes.All {
		// Use the runtime token id (TokenIndex), matching la.TypeId at runtime.
		// Keyword-backed tokens alias their keyword and share its id.
		varNameToId[tokenType.VarName] = tokenType.TokenIndex
	}
	return varNameToId
}

// buildVarNameToName maps each token var name to the name of its runtime
// token type (core.TokenType.Name), the name diagnostics show.
func buildVarNameToName(tokenTypes GenerateTokenTypesResult) map[string]string {
	varNameToName := make(map[string]string, len(tokenTypes.TokenTypes.All))
	for _, tokenType := range tokenTypes.TokenTypes.All {
		varNameToName[tokenType.VarName] = tokenType.Name
	}
	// The name of a keyword's token type is its text without the quotes.
	for _, keyword := range tokenTypes.Keywords.Keywords {
		varNameToName[GeneratedTokenName(keyword)] = grammar.KeywordValue(keyword)
	}
	return varNameToName
}

func buildGroupVarNameToMembers(grammr grammar.Grammar, keywords GetAllKeywordsResult) map[string][]string {
	groups := make(map[string][]string)
	for _, tg := range grammr.TokenGroups() {
		varName := GeneratedTokenName(tg)
		groups[varName] = getAllTokenGroupMembers(tg, keywords)
	}
	for _, tm := range grammr.TokenModes() {
		for _, member := range tm.Members() {
			if tgu, ok := member.(grammar.TokenGroupUsage); ok {
				tg := tgu.Group()
				varName := GeneratedTokenName(tg)
				groups[varName] = getAllTokenGroupMembers(tg, keywords)
			}
		}
	}
	return groups
}

func getLeafIdsForVarName(varName string, varNameToId map[string]int, groupMembers map[string][]string) []int {
	if members, ok := groupMembers[varName]; ok {
		seen := map[int]bool{}
		var result []int
		for _, member := range members {
			for _, id := range getLeafIdsForVarName(member, varNameToId, groupMembers) {
				if !seen[id] {
					seen[id] = true
					result = append(result, id)
				}
			}
		}
		return result
	}
	if id, ok := varNameToId[varName]; ok {
		return []int{id}
	}
	return nil
}

func generateLL1Lookahead(node codegen.Node, name string, lookahead LL1Decision, varNameToId map[string]int, varNameToName map[string]string, groupMembers map[string][]string) {
	// Token ids may be sparse (keyword-backed tokens alias their keyword), so
	// size the lookup by the largest id rather than the number of var names.
	maxId := 0
	for _, id := range varNameToId {
		if id > maxId {
			maxId = id
		}
	}
	lookup := make([]int, maxId+1)
	for i := range lookup {
		lookup[i] = -1
	}

	seen := map[string]bool{}
	var typeNames []string
	for altIdx, option := range lookahead {
		for _, varName := range option {
			if !seen[varName] {
				seen[varName] = true
				typeNames = append(typeNames, varName)
			}
			for _, leafId := range getLeafIdsForVarName(varName, varNameToId, groupMembers) {
				if leafId > 0 && leafId <= maxId {
					lookup[leafId] = altIdx
				}
			}
		}
	}

	// Types is only used for the expected tokens of a no-viable-alternative
	// diagnostic: sort it by token name, like the ATN simulator sorts its
	// expected tokens, so both prediction paths list them in the same order.
	slices.SortStableFunc(typeNames, func(a, b string) int {
		return strings.Compare(varNameToName[a], varNameToName[b])
	})

	lookupParts := make([]string, 0, len(lookup))
	for i, v := range lookup {
		if v >= 0 {
			lookupParts = append(lookupParts, strconv.Itoa(i)+": "+strconv.Itoa(v+1))
		}
	}

	node.AppendLine("var ", name, " = parser.LL1Lookahead{")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("Types:  []*core.TokenType{", strings.Join(typeNames, ", "), "},")
		n.AppendLine("Lookup: []int{", strings.Join(lookupParts, ", "), "},")
	})
	node.AppendLine("}")
}

// ll1DecisionOpt builds the single-option LL(1) table for a cardinality
// guard (?, *, +) from the ATN. The guard enters/continues the element when the
// next token is in the FIRST set of the loop body, which is the FIRST set of the
// guard state's enter transition (transition 0; transition 1 is the exit edge).
func ll1DecisionOpt(atnData *parserATNData, element grammar.Element) LL1Decision {
	if atnData == nil {
		return nil
	}
	// The ATN keys a cardinality guard by the element it actually wraps. For an
	// assignment that is the assignable value (the keyword/rule/alternatives),
	// not the Assignment wrapper - mirror the adaptive-map keying.
	key := element
	if assignment, ok := element.(grammar.Assignment); ok {
		if value, ok := assignment.Value().(grammar.Element); ok {
			key = value
		}
	}
	ds := atnData.loopDecision[key]
	if ds == nil || len(ds.Transitions) == 0 {
		return nil
	}
	return LL1Decision{
		atnData.firstSetOption(ds.Transitions[0].Target()),
	}
}
