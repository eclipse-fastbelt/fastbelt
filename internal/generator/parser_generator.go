// Copyright 2025 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package generator

import (
	ctx "context"
	"strconv"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/util/codegen"
)

// ParserGeneratorContext carries the grammar, per-decision lookahead values,
// and generator-mode flags shared by all emit functions.
type ParserGeneratorContext struct {
	grammar         grammar.Grammar
	lookaheads      map[core.AstNode]LookaheadValue // cardinality-guard decisions
	orLookaheads    map[core.AstNode]LookaheadValue // alternative-selection decisions
	inCompositeRule bool
	atnData         *parserATNData // nil when ATN not built (degenerate grammar)
	// completion distinguishes parser_gen.go (false) from completion_parser_gen.go
	// (true). In completion mode, AST-construction emits are suppressed and
	// CompletionParserState bookkeeping (EnterRule, RecordSnapshot) is
	// inserted instead.
	completion bool
	// counter for unique Go loop labels (loop0, loop1, ...)
	// Only used when the generator can combine an Alternatives node with its loop
	loopLabelSeq int
	// lazyCurrent is active while generating a rule that allocates its `current`
	// node on demand: at least one path replaces `current` before touching it,
	// so the eager placeholder allocation would be pure garbage on that path.
	// Rules without such a path keep the eager allocation and identical output.
	lazyCurrent bool
	// currentNil is true while `current` is statically known to be nil on the
	// emission path of a lazyCurrent rule.
	currentNil bool
	// currentType is the rule return type used to materialize a lazy `current`.
	currentType string
	// deferredTokens lists keyword tokens consumed while `current` was still
	// nil, held in local variables until `current` exists: they are appended
	// when a placeholder node is materialized, or prepended to the result of an
	// unassigned rule call that replaces `current` (see generateGroupParser).
	deferredTokens []deferredToken
	// deferredSeq numbers the deferred token variables (kw0, kw1, ...) within a rule.
	deferredSeq int
}

func newParserGeneratorContext(grammr grammar.Grammar, atnData *parserATNData, completion bool) *ParserGeneratorContext {
	context := &ParserGeneratorContext{
		grammar:      grammr,
		lookaheads:   make(map[core.AstNode]LookaheadValue),
		orLookaheads: make(map[core.AstNode]LookaheadValue),
		atnData:      atnData,
		completion:   completion,
	}
	populateContext(context)
	return context
}

// canCombineAltsWithLoop reports whether an Alternatives node can have its loop
// guard merged with its OR switch. When combined, the OR lookahead drives both
// the entry/continuation decision and alternative selection with a single call,
// eliminating the separate guard variable. Requires both decisions to be static LL(1).
func (ctx *ParserGeneratorContext) canCombineAltsWithLoop(alts grammar.Alternatives) bool {
	if len(alts.Alts()) <= 1 {
		return false
	}
	if ctx.atnData == nil {
		return false
	}
	_, loopIsAdaptive := ctx.atnData.loopAdaptive[alts]
	_, orIsAdaptive := ctx.atnData.orAdaptive[alts]
	return !loopIsAdaptive && !orIsAdaptive
}

// canCombineAlternatives is canCombineAltsWithLoop restricted to Alternatives
// nodes whose own cardinality is non-One (so the loop guard is on the Alternatives
// itself, not on a wrapping Assignment or Group).
func (ctx *ParserGeneratorContext) canCombineAlternatives(alts grammar.Alternatives) bool {
	return alts.Cardinality() != CardinalityOne && ctx.canCombineAltsWithLoop(alts)
}

func (ctx *ParserGeneratorContext) nextLoopLabel() string {
	label := "loop" + strconv.Itoa(ctx.loopLabelSeq)
	ctx.loopLabelSeq++
	return label
}

func GenerateParser(grammr grammar.Grammar, entryRules []grammar.ParserRule, packageName string, tokenTypes GenerateTokenTypesResult, atnData *parserATNData) string {
	context := newParserGeneratorContext(grammr, atnData, false)
	node := NewRootNode()
	node.AppendLine("package ", packageName)
	node.AppendLine()
	node.AppendLine("import (")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("\"context\"").AppendLine()
		n.AppendLine("core \"typefox.dev/fastbelt\"")
		n.AppendLine("\"typefox.dev/fastbelt/parser\"")
		n.AppendLine("\"typefox.dev/fastbelt/util/service\"")
	})
	node.AppendLine(")")
	node.AppendLine()

	node.AppendLine("type Parser struct {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("state *parser.ParserState")
		n.AppendLine("sc *service.Container")
		n.AppendLine("referencesConstructor ", grammr.Name(), "ReferencesConstructor")
		n.AppendLine("lookahead ", grammr.Name(), "ParserLookahead")
		generateInfixFoldFields(n, grammr)
	})
	node.AppendLine("}")
	node.AppendLine()

	node.AppendLine("func (p *Parser) Parse(ctx context.Context, document *core.Document) {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("if ctx == nil {")
		n.AppendLine("    ctx = context.Background()")
		n.AppendLine("}")
		n.AppendLine("recovery := p.sc.MustGet[parser.ErrorRecoveryStrategy]()")
		n.AppendLine("messages := p.sc.MustGet[parser.ErrorMessageProvider]()")
		n.AppendLine("referencesConstructor := p.sc.MustGet[", grammr.Name(), "ReferencesConstructor]()")
		n.AppendLine("lookahead := p.sc.MustGet[", grammr.Name(), "ParserLookahead]()")
		n.AppendLine("cp := &Parser{")
		n.AppendLine("    sc: p.sc,")
		n.AppendLine("    referencesConstructor: referencesConstructor,")
		n.AppendLine("    lookahead: lookahead,")
		n.AppendLine("    state: parser.NewParserState(ctx, document.Tokens, ATN(), recovery, messages),")
		n.AppendLine("}")
		assign := "result := "
		if len(entryRules) > 1 {
			n.AppendLine("var result core.AstNode")
			assign = "result = "
		}
		emitEntryDispatch(n, "p.sc", assign, entryRules)
		n.AppendLine("if ctx.Err() != nil {")
		n.AppendLine("    return")
		n.AppendLine("}")
		n.AppendLine("cp.state.ExpectEndOfInput()")
		n.AppendLine("document.ParserErrors = cp.state.Errors()")
		n.AppendLine("document.Root = result")
		n.AppendLine("core.AssignContainers(document)")
	})
	node.AppendLine("}")
	node.AppendLine()
	node.AppendLine("func NewParser(sc *service.Container) *Parser {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("return &Parser{")
		n.AppendLine("	sc: sc,")
		n.AppendLine("}")
	})
	node.AppendLine("}")
	node.AppendLine()

	for _, rule := range grammr.Rules() {
		generateParseFunction(node, context, rule)
	}
	for _, composite := range grammr.Composites() {
		generateCompositeParseFunction(node, context, composite)
	}
	groupMembers := buildGroupVarNameToMembers(grammr, tokenTypes.Keywords)
	for _, infix := range grammr.InfixRules() {
		generateInfixParseFunction(node, context, infix, groupMembers)
	}

	return FormatIfPossible(node.String())
}

// emitEntryDispatch emits the call of the entry rule for the main and the
// completion parser. With several entry rules, it emits a switch over the
// language index returned by the LanguageSelector. Index 0 is the fallback.
func emitEntryDispatch(node codegen.Node, containerExpr, assign string, entryRules []grammar.ParserRule) {
	if len(entryRules) <= 1 {
		node.AppendLine(assign, "cp.Parse", entryRules[0].Name(), "()")
		return
	}
	node.AppendLine("selector := ", containerExpr, ".MustGet[core.LanguageSelector]()")
	node.AppendLine("switch i, _ := selector.Select(document.URI); i {")
	for i := 1; i < len(entryRules); i++ {
		node.AppendLine("case ", strconv.Itoa(i), ":")
		node.Indent(func(n codegen.Node) {
			n.AppendLine(assign, "cp.Parse", entryRules[i].Name(), "()")
		})
	}
	node.AppendLine("default:")
	node.Indent(func(n codegen.Node) {
		n.AppendLine(assign, "cp.Parse", entryRules[0].Name(), "()")
	})
	node.AppendLine("}")
}

// GenerateCompletionParser emits completion_parser_gen.go - a peer of
// parser_gen.go that mirrors the main parser's control flow but skips every
// AST-mutation call and instead records the CompletionParserState bookkeeping
// (rule stack, ATN snapshots, assignment markers) the completion provider needs.
//
// The generated file reuses the lookahead tables and ATN builder defined by
// GenerateParser/EmitGoSource, so it must be emitted into the same package.
func GenerateCompletionParser(grammr grammar.Grammar, entryRules []grammar.ParserRule, packageName string, tokenTypes GenerateTokenTypesResult, atnData *parserATNData) string {
	context := newParserGeneratorContext(grammr, atnData, true)
	node := NewRootNode()
	node.AppendLine("package ", packageName)
	node.AppendLine()
	node.AppendLine("import (")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("\"context\"")
		n.AppendLine("core \"typefox.dev/fastbelt\"")
		n.AppendLine("\"typefox.dev/fastbelt/parser\"")
		n.AppendLine("\"typefox.dev/fastbelt/util/service\"")
	})
	node.AppendLine(")")
	node.AppendLine()

	node.AppendLine("type CompletionParser struct {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("state *parser.ParserState")
		n.AppendLine("cp *parser.CompletionParserState")
		n.AppendLine("sc *service.Container")
		n.AppendLine("atn func() *parser.RuntimeATN")
		n.AppendLine("lookahead ", grammr.Name(), "ParserLookahead")
	})
	node.AppendLine("}")
	node.AppendLine()

	node.AppendLine("func NewCompletionParser(sc *service.Container) *CompletionParser {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("return &CompletionParser{")
		n.AppendLine("	sc: sc,")
		n.AppendLine("	atn: ATN,")
		n.AppendLine("}")
	})
	node.AppendLine("}")
	node.AppendLine()

	node.AppendLine("// Parse runs the completion parser over the given prefix tokens (typically")
	node.AppendLine("// the document's tokens up to the cursor) and returns the recorded")
	node.AppendLine("// snapshots and rule stack. The completion provider feeds that result into")
	node.AppendLine("// the ATN simulator.")
	node.AppendLine("func (p *CompletionParser) Parse(ctx context.Context, ", completionDocParam(entryRules), " tokens []core.Token) *parser.CompletionParseResult {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("messages := p.sc.MustGet[parser.ErrorMessageProvider]()")
		n.AppendLine("recovery := p.sc.MustGet[parser.ErrorRecoveryStrategy]()")
		n.AppendLine("lookahead := p.sc.MustGet[", grammr.Name(), "ParserLookahead]()")
		n.AppendLine("cp := &CompletionParser{sc: p.sc, atn: p.atn, lookahead: lookahead}")
		n.AppendLine("cp.state = parser.NewParserState(ctx, tokens, p.atn(), recovery, messages)")
		n.AppendLine("cp.cp = parser.NewCompletionParserState(cp.state)")
		emitEntryDispatch(n, "cp.sc", "", entryRules)
		n.AppendLine("return cp.cp.Result(tokens)")
	})
	node.AppendLine("}")
	node.AppendLine()

	for _, rule := range grammr.Rules() {
		generateParseFunction(node, context, rule)
	}
	for _, composite := range grammr.Composites() {
		generateCompositeParseFunction(node, context, composite)
	}
	for _, infix := range grammr.InfixRules() {
		generateInfixParseFunction(node, context, infix, nil)
	}

	return FormatIfPossible(node.String())
}

// completionDocParam returns the document parameter of the generated
// CompletionParser.Parse. It is unused ("_") for a single entry rule.
func completionDocParam(entryRules []grammar.ParserRule) string {
	if len(entryRules) <= 1 {
		return "_ *core.Document,"
	}
	return "document *core.Document,"
}

// orExit describes the default arm of a generated alternatives switch, i.e.
// what happens when the lookahead predicts none of the alternatives:
//
//   - zero value: no default arm, the switch is skipped (optional content)
//   - reportError: a no-viable-alternative error is reported
//   - breakLabel: the enclosing loop is left
//   - both: the enclosing `first` loop is left after its first iteration; in
//     the first iteration the error is reported instead (one-or-more content)
type orExit struct {
	breakLabel  string
	reportError bool
}

// generateOrSwitch emits the switch over the predicted alternative of alts.
// emitCase writes the body of one alternative.
func generateOrSwitch(node codegen.Node, context *ParserGeneratorContext, alts grammar.Alternatives, exit orExit, emitCase func(codegen.Node, grammar.Element)) {
	// The failure descriptor is bound only when the default arm reads it;
	// an unused variable would not compile.
	failure := "_"
	if exit.reportError {
		failure = "failure"
	}
	node.AppendLine("switch prediction, ", failure, " := p.lookahead.", context.orLookaheads[alts].name, "(p.state); prediction {")
	for i, alt := range alts.Alts() {
		node.AppendLine("case ", strconv.Itoa(i), ":")
		node.Indent(func(in codegen.Node) {
			emitCase(in, alt)
		})
	}
	if exit.breakLabel != "" || exit.reportError {
		node.AppendLine("default:")
		node.Indent(func(in codegen.Node) {
			switch {
			case exit.breakLabel != "" && exit.reportError:
				in.AppendLine("if !first {")
				in.Indent(func(iin codegen.Node) {
					iin.AppendLine("break " + exit.breakLabel)
				})
				in.AppendLine("}")
			case exit.breakLabel != "":
				in.AppendLine("break " + exit.breakLabel)
			}
			if exit.reportError {
				in.AppendLine("p.state.AppendError(p.state.Messages().NoViableAlternative(failure), failure.Token)")
			}
		})
	}
	node.AppendLine("}")
}

// guardCall returns the boolean entry/continuation guard expression for a
// cardinality decision.
func guardCall(context *ParserGeneratorContext, element core.AstNode) string {
	return "p.lookahead." + context.lookaheads[element].name + "(p.state)"
}

// buildSyncCall returns the Go statement to emit for a Sync call at the given
// element's decision state, or "" if no decision state is known.
//
// In completion mode the statement also records an ATN snapshot at the same
// state index, giving the completion provider a starting point for the simulator
// at every branch boundary.
func buildSyncCall(context *ParserGeneratorContext, el core.AstNode) string {
	if context.atnData == nil {
		return ""
	}
	name, ok := context.atnData.decisionStateName[el]
	if !ok {
		return ""
	}
	if context.completion {
		return "p.cp.RecordSnapshot(" + name + "); p.state.Sync(" + name + ")"
	}
	return "p.state.Sync(" + name + ")"
}

func generateParseFunction(node codegen.Node, context *ParserGeneratorContext, rule grammar.ParserRule) {
	returnType := grammar.FindReturnType(rule, ctx.Background())
	if returnType == nil {
		panic("Unable to find return type for rule: " + rule.Name())
	}
	context.inCompositeRule = false
	if context.completion {
		generateCompletionParseFunction(node, context, rule, returnType.Name())
		return
	}
	node.AppendLine("func (p *Parser) Parse", rule.Name(), "() ", returnType.Name(), " {")
	node.Indent(func(n codegen.Node) {
		lazy := firstCurrentTouch(rule.Body()) == touchReplace
		context.lazyCurrent = lazy
		context.currentNil = lazy
		context.currentType = returnType.Name()
		context.deferredTokens = nil
		context.deferredSeq = 0
		if lazy {
			// At least one path replaces `current` before touching it, so
			// the placeholder node is only allocated where actually needed.
			if !delegatesWithoutStart(rule.Body()) {
				n.AppendLine("startPos := p.state.LA(1).Range.Start")
			}
			n.AppendLine("var current ", returnType.Name())
		} else {
			n.AppendLine("current := New", returnType.Name(), "()")
			n.AppendLine("current.SetTextRangeStart(p.state.LA(1).Range.Start)")
		}
		// Generate new lexical scope for actions that immediately trigger on rule start
		n.AppendLine("{")
		generateAbstractElementParser(n, context, rule.Body())
		n.AppendLine("}")
		context.materializeCurrentGuard(n)
		context.lazyCurrent = false
		n.AppendLine("current.SetTextRangeEnd(p.state.LA(0).Range.End)")
		n.AppendLine("return current")
	})
	node.AppendLine("}")
	node.AppendLine()
}

func generateCompositeParseFunction(node codegen.Node, context *ParserGeneratorContext, rule grammar.CompositeRule) {
	context.inCompositeRule = true
	if context.completion {
		generateCompletionParseFunction(node, context, rule, "")
		return
	}
	node.AppendLine("func (p *Parser) Parse", rule.Name(), "(current core.CompositeNode) {")
	node.Indent(func(n codegen.Node) {
		generateAbstractElementParser(n, context, rule.Body())
	})
	node.AppendLine("}")
	node.AppendLine()
}

// generateCompletionParseFunction emits the completion-parser function of a
// parser or composite rule. It builds no AST, so both kinds share one shape;
// typeName is the rule's return type, empty for composite rules.
func generateCompletionParseFunction(node codegen.Node, context *ParserGeneratorContext, rule grammar.AbstractRuleWithBody, typeName string) {
	node.AppendLine("func (p *CompletionParser) Parse", rule.Name(), "() {")
	node.Indent(func(n codegen.Node) {
		n.AppendLine("p.cp.EnterRule(", strconv.Quote(typeName), ", ", context.atnData.ruleStart(rule), ")")
		n.AppendLine("defer p.cp.ExitRule()")
		generateAbstractElementParser(n, context, rule.Body())
	})
	node.AppendLine("}")
	node.AppendLine()
}

// receiverType is the Go struct name that owns the generated Parse methods.
func (c *ParserGeneratorContext) receiverType() string {
	if c.completion {
		return "CompletionParser"
	}
	return "Parser"
}

func generateAbstractElementParser(node codegen.Node, context *ParserGeneratorContext, element grammar.Element) {
	if context.currentNil && element.Cardinality() != CardinalityOne {
		// Optional/repeated content may run zero or several times, so a lazy
		// `current` must be materialized before entering it.
		context.ensureCurrent(node)
	}
	switch e := element.(type) {
	case grammar.Alternatives:
		generateAlternativesParser(node, context, e)
	case grammar.Group:
		generateGroupParser(node, context, e)
	case grammar.Action:
		if context.completion {
			// Actions only mutate AST structure (re-anchoring current); they
			// consume no tokens and have no ATN impact, so completion parser
			// emits nothing for them.
			return
		}
		if context.currentNil && e.Property() == nil {
			// `current` is still unallocated: the action node takes its place
			// directly, with no tokens or range to inherit.
			node.AppendLine("{")
			node.Indent(func(n codegen.Node) {
				n.AppendLine("result := New", e.Type().Text(), "()")
				n.AppendLine("result.SetTextRangeStart(startPos)")
				n.AppendLine("current = result")
				context.flushDeferredAppend(n)
			})
			node.AppendLine("}")
			node.AppendLine("current := current.(", e.Type().Text(), ")")
			context.currentNil = false
			return
		}
		context.ensureCurrent(node)
		node.AppendLine("{")
		node.Indent(func(n codegen.Node) {
			n.AppendLine("result := New", e.Type().Text(), "()")
			// Inherit range from previous node
			n.AppendLine("result.SetTextRange(current.TextRange())")
			if e.Property() != nil {
				if e.Operator() == "+=" {
					n.AppendLine("result.Set", e.Property().Text(), "Item(current)")
				} else {
					n.AppendLine("result.Set", e.Property().Text(), "(current)")
				}
				// Ensure that the previous node has a valid range ending
				n.AppendLine("current.SetTextRangeEnd(p.state.LA(0).Range.End)")
				n.AppendLine("current = result")
			} else {
				// If there is no property to assign, just merge tokens
				n.AppendLine("core.AssignTokens(result, current.Tokens())")
				n.AppendLine("current = result")
			}
		})
		node.AppendLine("}")
		node.AppendLine("current := current.(", e.Type().Text(), ")")
	case grammar.Keyword:
		node.AppendLine("{")
		node.Indent(func(indent codegen.Node) {
			context.ensureCurrent(indent)
			generateKeywordParser(indent, context, e)
		})
		node.AppendLine("}")
	case grammar.RuleCall:
		node.AppendLine("{")
		node.Indent(func(indent codegen.Node) {
			if !ruleCallReplacesCurrent(e) {
				// Token rule calls append to current instead of replacing it.
				context.ensureCurrent(indent)
			}
			resultName := generateRuleCallParser(indent, context, e)
			if context.completion {
				return
			}
			if resultName == "result" && !context.inCompositeRule {
				if context.currentNil {
					// `current` is still unallocated; any keywords consumed so
					// far are held in locals and prepended to the result.
					indent.AppendLine("current = result")
					context.flushDeferredPrepend(indent)
					context.currentNil = false
				} else {
					// Unassigned rule call result - merge into current node
					indent.AppendLine("core.MergeTokens(result, current.Tokens())")
					indent.AppendLine("current = result")
				}
			}
		})
		node.AppendLine("}")
	case grammar.Assignment:
		node.AppendLine("{")
		node.Indent(func(indent codegen.Node) {
			context.ensureCurrent(indent)
			// Decision states in the ATN are keyed by the assignable value
			// (RuleCall, Keyword, etc.), not by the Assignment wrapper itself.
			syncCall := buildSyncCall(context, e.Value())
			store := storeAssignedValue(context, e)
			// When the value is a combinable Alternatives, use the combined path
			// that folds the loop guard into the OR switch's default case.
			if alts, ok := e.Value().(grammar.Alternatives); ok && element.Cardinality() != CardinalityOne && context.canCombineAltsWithLoop(alts) {
				generateCombinedLoop(indent, context, alts, syncCall, element.Cardinality(), assignableCase(context, store))
				return
			}
			generateCardinality(indent, func(n codegen.Node) {
				generateAssignable(n, context, e.Value(), store)
			}, func(n codegen.Node) {
				n.Append(guardCall(context, element))
			}, syncCall, element.Cardinality())
		})
		node.AppendLine("}")
	}
}

// storeAssignedValue returns the callback that stores a parsed value, held in
// the generated variable resultName, in the property of the assignment.
func storeAssignedValue(context *ParserGeneratorContext, e grammar.Assignment) func(node codegen.Node, resultName string) {
	return func(node codegen.Node, resultName string) {
		if context.completion {
			return
		}
		node.AppendLine("if ", resultName, " != nil {")
		if _, ok := e.Value().(grammar.CrossRef); ok {
			// For cross-references, we need to create a Reference object
			resultName = "p.referencesConstructor." + getDeclaringInterface(e) + e.Property().Text() + "(current, " + resultName + ")"
		}
		setter := "current.Set" + e.Property().Text()
		if e.Operator() == "+=" {
			setter += "Item"
		}
		node.Indent(func(in codegen.Node) {
			in.AppendLine(setter, "(", resultName, ")")
		})
		node.AppendLine("}")
	}
}

func generateAssignable(node codegen.Node, context *ParserGeneratorContext, assignable grammar.Assignable, cb func(node codegen.Node, resultName string)) {
	switch a := assignable.(type) {
	case grammar.CrossRef:
		cb(node, generateRuleCallParser(node, context, a.Rule()))
	case grammar.Keyword:
		cb(node, generateKeywordParser(node, context, a))
	case grammar.RuleCall:
		cb(node, generateRuleCallParser(node, context, a))
	case grammar.Alternatives:
		// Any cardinality guard of the enclosing assignment has already passed
		// here, so a failed prediction is a genuine syntax error.
		generateOrSwitch(node, context, a, orExit{reportError: true}, assignableCase(context, cb))
	default:
		panic("Unresolved assignment assignable")
	}
}

// assignableCase returns the case emitter for the alternatives of an assigned
// value: each alternative is parsed and handed to cb.
func assignableCase(context *ParserGeneratorContext, cb func(node codegen.Node, resultName string)) func(codegen.Node, grammar.Element) {
	return func(node codegen.Node, alt grammar.Element) {
		if assignable, ok := alt.(grammar.Assignable); ok {
			generateAssignable(node, context, assignable, cb)
		}
	}
}

func generateGroupParser(node codegen.Node, context *ParserGeneratorContext, group grammar.Group) {
	syncCall := buildSyncCall(context, group)
	generateCardinality(node, func(n codegen.Node) {
		n.Indent(func(in codegen.Node) {
			elements := group.Elements()
			deferred := 0
			if context.lazyCurrent && context.currentNil && !context.completion {
				deferred = deferrableKeywordRun(elements)
			}
			for i, element := range elements {
				if i < deferred {
					context.deferKeyword(in, element.(grammar.Keyword))
					continue
				}
				generateAbstractElementParser(in, context, element)
			}
		})
	}, func(n codegen.Node) {
		n.Append(guardCall(context, group))
	}, syncCall, group.Cardinality())
}

func generateKeywordParser(node codegen.Node, context *ParserGeneratorContext, keyword grammar.Keyword) string {
	generateCardinality(node, func(n codegen.Node) {
		if context.completion {
			n.AppendLine("p.state.Consume(", GeneratedTokenName(keyword), ")")
		} else {
			n.AppendLine("token := p.state.Consume(", GeneratedTokenName(keyword), ")")
			n.AppendLine("core.AssignToken(current, token, ", context.atnData.elementStateName(keyword), ")")
		}
	}, func(n codegen.Node) { n.Append(guardCall(context, keyword)) }, "", keyword.Cardinality())
	return "token"
}

func generateRuleCallParser(node codegen.Node, context *ParserGeneratorContext, ruleCall grammar.RuleCall) string {
	target := ruleCall.Rule().Ref(ctx.Background())
	tokenRule, isToken := target.(grammar.AbstractTokenRule)
	_, isComposite := target.(grammar.CompositeRule)
	// call emits the invocation of the target's Parse function, bracketed by the
	// rule-stack bookkeeping. assign is an optional "result := " prefix.
	call := func(n codegen.Node, assign, arg string) {
		n.AppendLine("p.state.EnterRule(", context.atnData.followState(ruleCall), ")")
		n.AppendLine(assign, "p.Parse", target.Name(), "(", arg, ")")
		n.AppendLine("p.state.ExitRule()")
	}
	generateCardinality(node, func(n codegen.Node) {
		switch {
		case isToken && context.completion:
			n.AppendLine("p.state.Consume(", GeneratedTokenName(tokenRule), ")")
		case isToken:
			n.AppendLine("token := p.state.Consume(", GeneratedTokenName(tokenRule), ")")
			n.AppendLine("core.AssignToken(current, token, ", context.atnData.elementStateName(ruleCall), ")")
		case context.completion:
			// Completion parse functions build no AST: every rule kind,
			// composite rules included, takes no argument and returns nothing.
			call(n, "", "")
		case isComposite && context.inCompositeRule:
			call(n, "", "current")
		case isComposite:
			n.AppendLine("result := core.NewCompositeNode()")
			n.AppendLine("result.SetTextRangeStart(p.state.LA(1).Range.Start)")
			call(n, "", "result")
			n.AppendLine("result.SetTextRangeEnd(p.state.LA(0).Range.End)")
		default:
			call(n, "result := ", "")
		}
	}, func(n codegen.Node) { n.Append(guardCall(context, ruleCall)) }, "", ruleCall.Cardinality())
	if isToken {
		return "token"
	}
	return "result"
}

func generateAlternativesParser(node codegen.Node, context *ParserGeneratorContext, alts grammar.Alternatives) {
	syncCall := buildSyncCall(context, alts)
	if context.canCombineAlternatives(alts) {
		generateCombinedLoop(node, context, alts, syncCall, alts.Cardinality(), func(n codegen.Node, alt grammar.Element) {
			generateAbstractElementParser(n, context, alt)
		})
		return
	}
	// When `current` is still unallocated, each alternative starts from the
	// unallocated state independently; the guard after the switch covers the
	// branches (including the no-viable default) that did not allocate.
	lazyBranches := context.currentNil
	// Keywords deferred before the switch are declared in the enclosing scope;
	// every branch flushes them on its own, and so does the guard after the
	// switch for the branches that allocated nothing.
	deferredBefore := append([]deferredToken(nil), context.deferredTokens...)
	generateCardinality(node, func(n codegen.Node) {
		generateOrSwitch(n, context, alts, orExit{reportError: true}, func(in codegen.Node, alt grammar.Element) {
			if lazyBranches {
				context.currentNil = true
				context.deferredTokens = append([]deferredToken(nil), deferredBefore...)
			}
			generateAbstractElementParser(in, context, alt)
			if len(context.deferredTokens) > len(deferredBefore) {
				// The branch deferred keywords of its own but never
				// allocated `current`; flush them while they are in scope.
				context.ensureCurrent(in)
			}
		})
		if lazyBranches {
			context.currentNil = true
			context.deferredTokens = deferredBefore
			context.materializeCurrentGuard(n)
		}
	}, func(n codegen.Node) {
		n.Append(guardCall(context, alts))
	}, syncCall, alts.Cardinality())
}

// generateCombinedLoop emits the shared loop/optional pattern for decisions
// where the OR lookahead drives both the entry/continuation guard and the
// alternative selection. The loop structure is identical for both bare
// Alternatives and Assignment-wrapped Alternatives; only the case bodies differ,
// so emitCase is the caller's responsibility.
func generateCombinedLoop(node codegen.Node, context *ParserGeneratorContext, alts grammar.Alternatives, syncCall, cardinality string, emitCase func(codegen.Node, grammar.Element)) {
	sync := func(n codegen.Node) {
		if syncCall != "" {
			n.AppendLine(syncCall)
		}
	}
	switch cardinality {
	case CardinalityOptional:
		sync(node)
		generateOrSwitch(node, context, alts, orExit{}, emitCase)
	case CardinalityZeroOrMore:
		sync(node)
		label := context.nextLoopLabel()
		node.AppendLine(label + ":")
		node.AppendLine("for {")
		node.Indent(func(n codegen.Node) {
			generateOrSwitch(n, context, alts, orExit{breakLabel: label}, emitCase)
			sync(n)
		})
		node.AppendLine("}")
	case CardinalityOneOrMore:
		label := context.nextLoopLabel()
		node.AppendLine(label + ":")
		node.AppendLine("for first := true; ; first = false {")
		node.Indent(func(n codegen.Node) {
			generateOrSwitch(n, context, alts, orExit{breakLabel: label, reportError: true}, emitCase)
			sync(n)
		})
		node.AppendLine("}")
	}
}

// generateCardinality emits the loop/guard wrapper for a single grammar element.
// syncCall (if non-empty) is a Sync statement emitted before the guard and
// re-emitted at the bottom of each loop iteration to discard unexpected tokens
// before the next guard check. It replaces the old codegen.Callback preGuard
// pattern to avoid scattered nil checks.
func generateCardinality(node codegen.Node, element, lookahead codegen.Callback, syncCall, cardinality string) {
	switch cardinality {
	case CardinalityOne:
		element(node)
	case CardinalityOptional:
		if syncCall != "" {
			node.AppendLine(syncCall)
		}
		node.Append("if ")
		lookahead(node)
		node.AppendLine(" {")
		node.Indent(element)
		node.AppendLine("}")
	case CardinalityZeroOrMore:
		if syncCall != "" {
			node.AppendLine(syncCall)
		}
		node.Append("for ")
		lookahead(node)
		node.AppendLine(" {")
		node.Indent(func(n codegen.Node) {
			element(n)
			if syncCall != "" {
				n.AppendLine(syncCall)
			}
		})
		node.AppendLine("}")
	case CardinalityOneOrMore:
		node.Append("for ok := true; ok; ok = ")
		lookahead(node)
		node.AppendLine(" {")
		node.Indent(func(n codegen.Node) {
			element(n)
			if syncCall != "" {
				n.AppendLine(syncCall)
			}
		})
		node.AppendLine("}")
	}
}

// getDeclaringInterface returns the name of the interface that declares the
// property being assigned. The ReferencesConstructor methods are named after
// the interface that declares the field, which may be a parent (extended)
// interface of the current rule's return type - so resolve the property
// reference to its exact Field node and use that field's container.
func getDeclaringInterface(assignment grammar.Assignment) string {
	field := assignment.Property().Ref(ctx.Background())
	if field == nil {
		panic("Unresolved property reference: " + assignment.Property().Text())
	}
	iface, ok := field.Container().(grammar.Interface)
	if !ok {
		panic("Property is not declared on an interface: " + field.Name())
	}
	return iface.Name()
}
