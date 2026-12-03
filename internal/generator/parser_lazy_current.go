// Copyright 2025 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package generator

import (
	"context"
	"strconv"

	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/util/codegen"
)

// deferredToken is a keyword token held in a local variable of the generated
// parse function until the node it belongs to exists.
type deferredToken struct {
	varName string
	kind    string
}

// deferKeyword emits the consume of a keyword into a fresh local variable and
// records it for the next flush.
func (c *ParserGeneratorContext) deferKeyword(node codegen.Node, keyword grammar.Keyword) {
	varName := "kw" + strconv.Itoa(c.deferredSeq)
	c.deferredSeq++
	node.AppendLine(varName, " := p.state.Consume(", GeneratedTokenName(keyword), ")")
	c.deferredTokens = append(c.deferredTokens, deferredToken{varName: varName, kind: c.atnData.elementStateName(keyword)})
}

// flushDeferredAppend appends the deferred tokens to a freshly materialized `current`.
func (c *ParserGeneratorContext) flushDeferredAppend(node codegen.Node) {
	for _, t := range c.deferredTokens {
		node.AppendLine("core.AssignToken(current, ", t.varName, ", ", t.kind, ")")
	}
	c.deferredTokens = nil
}

// flushDeferredPrepend prepends the deferred tokens to a `current` that was just
// replaced by the result of an unassigned rule call, and widens its range to
// the rule start since the callee recorded only its own start.
func (c *ParserGeneratorContext) flushDeferredPrepend(node codegen.Node) {
	if len(c.deferredTokens) == 0 {
		return
	}
	for i := len(c.deferredTokens) - 1; i >= 0; i-- {
		t := c.deferredTokens[i]
		node.AppendLine("core.PrependToken(current, ", t.varName, ", ", t.kind, ")")
	}
	node.AppendLine("current.SetTextRangeStart(startPos)")
	c.deferredTokens = nil
}

// deferrableKeywordRun returns the number of leading keywords of elements that
// can be consumed before `current` exists: a run of keywords with cardinality
// one directly followed by an element that replaces `current` wholesale. Any
// other shape returns 0 and the keywords materialize `current` as usual.
func deferrableKeywordRun(elements []grammar.Element) int {
	n := 0
	for n < len(elements) && isDeferrableKeyword(elements[n]) {
		n++
	}
	if n == 0 || n == len(elements) || firstCurrentTouch(elements[n]) != touchReplace {
		return 0
	}
	return n
}

// isDeferrableKeyword reports whether element is a keyword whose consume can
// be deferred. Only cardinality one qualifies: deferKeyword emits an
// unconditional consume into a plain local variable. An optional keyword would
// need a lookahead guard, a nil-able variable and a nil check at flush time,
// and a repeated one a slice of tokens; those shapes are rare at the start of
// a rule and not worth the extra generated code, so they simply materialize
// `current` as before.
func isDeferrableKeyword(element grammar.Element) bool {
	_, ok := element.(grammar.Keyword)
	return ok && element.Cardinality() == CardinalityOne
}

// ensureCurrent materializes a deferred `current` node right before emitted
// code that reads or mutates it. No-op unless `current` is known to be nil.
func (c *ParserGeneratorContext) ensureCurrent(node codegen.Node) {
	c.ensureCurrentGuard(node, false)
}

// materializeCurrentGuard emits a nil-guarded materialization for join points
// where only some incoming paths allocated `current` (e.g. after a lazy
// alternatives switch, whose no-viable-alternative arm allocates nothing).
func (c *ParserGeneratorContext) materializeCurrentGuard(node codegen.Node) {
	c.ensureCurrentGuard(node, true)
}

func (c *ParserGeneratorContext) ensureCurrentGuard(node codegen.Node, guard bool) {
	if !c.lazyCurrent || !c.currentNil || c.completion {
		return
	}
	write := func(n codegen.Node) {
		n.AppendLine("current = New", c.currentType, "()")
		n.AppendLine("current.SetTextRangeStart(startPos)")
		c.flushDeferredAppend(n)
	}
	if guard {
		node.AppendLine("if current == nil {")
		node.Indent(func(n codegen.Node) {
			write(n)
		})
		node.AppendLine("}")
	} else {
		write(node)
	}
	c.currentNil = false
}

// currentTouch classifies how a grammar element first interacts with the
// enclosing rule's `current` node in emission order.
type currentTouch int

const (
	// touchNone: the element never touches current.
	touchNone currentTouch = iota
	// touchUse: the first touch reads or mutates current in place.
	touchUse
	// touchReplace: on at least one path the first touch replaces current
	// wholesale (unassigned rule call or property-less action).
	touchReplace
)

// ruleCallReplacesCurrent reports whether an unassigned call to the target rule
// replaces `current` wholesale; token rule calls append to current instead.
func ruleCallReplacesCurrent(ruleCall grammar.RuleCall) bool {
	switch ruleCall.Rule().Ref(context.Background()).(type) {
	case grammar.ParserRule, grammar.CompositeRule, grammar.InfixRule:
		return true
	}
	return false
}

// firstCurrentTouch computes the currentTouch classification of element. A rule
// qualifies for lazy `current` allocation iff its body classifies as
// touchReplace. Optional/repeated elements always classify as touchUse: their
// content may run zero or several times, so `current` must exist beforehand.
func firstCurrentTouch(element grammar.Element) currentTouch {
	if element.Cardinality() != CardinalityOne {
		return touchUse
	}
	switch e := element.(type) {
	case grammar.Action:
		if e.Property() != nil {
			return touchUse
		}
		return touchReplace
	case grammar.RuleCall:
		if ruleCallReplacesCurrent(e) {
			return touchReplace
		}
		return touchUse
	case grammar.Group:
		// Leading keywords are skipped: when the first real touch replaces
		// `current`, they are deferred and prepended to the replacement
		// (see deferrableKeywordRun); otherwise they use `current` as usual.
		sawKeyword := false
		for _, el := range e.Elements() {
			if isDeferrableKeyword(el) {
				sawKeyword = true
				continue
			}
			if touch := firstCurrentTouch(el); touch != touchNone {
				return touch
			}
		}
		if sawKeyword {
			return touchUse
		}
		return touchNone
	case grammar.Alternatives:
		result := touchNone
		for _, alt := range e.Alts() {
			switch firstCurrentTouch(alt) {
			case touchReplace:
				return touchReplace
			case touchUse:
				result = touchUse
			}
		}
		return result
	default:
		return touchUse
	}
}

// delegatesWithoutStart reports whether the lazy emission of element replaces
// `current` via a plain unassigned rule-call delegation on every path, in which
// case the rule-entry start position is never needed (the callee records the
// same start itself) and no `startPos` variable should be declared.
func delegatesWithoutStart(element grammar.Element) bool {
	if element.Cardinality() != CardinalityOne {
		return false
	}
	switch e := element.(type) {
	case grammar.RuleCall:
		return ruleCallReplacesCurrent(e)
	case grammar.Group:
		for _, el := range e.Elements() {
			if isDeferrableKeyword(el) {
				// Deferred keywords are prepended to the delegation result,
				// which then needs the rule start.
				return false
			}
			if firstCurrentTouch(el) == touchNone {
				continue
			}
			return delegatesWithoutStart(el)
		}
		return false
	}
	return false
}
