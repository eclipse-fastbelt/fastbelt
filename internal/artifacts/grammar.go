// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"context"
	"fmt"
	"reflect"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/internal/generator"
	"typefox.dev/fastbelt/internal/grammar"
)

// Grammar converts the grammar AST into its plugin mirror. It also returns
// the token declaration of each token type that has one, see
// [typefox.dev/fastbelt/cmd/pluginapi.BuildArtifacts.TokenDeclaration].
//
// g must be the grammar after [grammar.ExpandInfixRules]. nodeSources maps
// every parsed node to its source file, recorded before merging; g itself has
// no entry if it was merged from several files. Nodes without an entry were
// created by infix expansion: they are marked synthetic and located in the
// file of their infix rule. result and tts are the token types of g, see
// [TokenTypes].
//
// The conversion runs in two passes: the first creates all nodes, the second
// resolves the references between them. It fails on an unresolved reference
// or a node without a token index, which the build rules out beforehand.
func Grammar(g grammar.Grammar, nodeSources map[core.AstNode]ast.SourceFile, result generator.GenerateTokenTypesResult, tts []tokens.TokenType) (ast.Grammar, map[tokens.TokenType]ast.TokenDeclaration, error) {
	c := &grammarConverter{
		ctx:         context.Background(),
		root:        g,
		nodeSources: nodeSources,
		origins:     map[core.AstNode]core.AstNode{},
		result:      result,
		tts:         tts,
		nodes:       map[core.AstNode]ast.Node{},
	}
	// Infix expansion attaches the operator groups to the root, so the file
	// of a synthetic group cannot be found through its container. The group
	// is matched to its rule by the name ExpandInfixRules gives it; a parsed
	// group of that name would have made the expansion fail.
	for _, rule := range g.InfixRules() {
		name := grammar.InfixOperatorGroupName(rule)
		for _, group := range g.TokenGroups() {
			if _, parsed := nodeSources[group]; !parsed && group.Name() == name {
				c.origins[group] = rule
			}
		}
	}

	root := c.grammar(g)
	if c.err != nil {
		return nil, nil, c.err
	}
	for _, link := range c.links {
		if err := link(); err != nil {
			return nil, nil, err
		}
	}
	decls, err := c.tokenDeclarations()
	if err != nil {
		return nil, nil, err
	}
	return root, decls, nil
}

// grammarConverter holds the state of a [Grammar] conversion.
type grammarConverter struct {
	ctx         context.Context
	root        grammar.Grammar
	nodeSources map[core.AstNode]ast.SourceFile
	// origins maps the synthetic operator groups to their infix rules.
	origins map[core.AstNode]core.AstNode
	result  generator.GenerateTokenTypesResult
	tts     []tokens.TokenType
	// nodes maps every converted node to its mirror.
	nodes map[core.AstNode]ast.Node
	// links resolve the references once all nodes exist.
	links []func() error
	// err is the first error of the first pass.
	err error
}

// init registers n as the mirror of src and sets its container and location.
// It fails if src was created by infix expansion but n has no Synthetic flag.
// node is implemented by the node implementations, see [nodeImpl].
type node interface {
	ast.Node
	initNode(container ast.Node, location ast.Location)
}

func (c *grammarConverter) init(n node, src core.AstNode, container ast.Node) {
	if c.synthetic(src) {
		switch n.(type) {
		case ast.TokenGroup, ast.Keyword, ast.Group, ast.RuleCall:
		default:
			c.fail(fmt.Errorf("%T created by infix expansion cannot be flagged as synthetic", n))
		}
	}
	c.nodes[src] = n
	n.initNode(container, c.location(src))
}

func (c *grammarConverter) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

// sourceOf returns the file src was parsed from, or for a synthetic node the
// file of its infix rule. It is nil for the merged root.
func (c *grammarConverter) sourceOf(src core.AstNode) ast.SourceFile {
	for n := src; n != nil; n = n.Container() {
		if source, ok := c.nodeSources[n]; ok {
			return source
		}
		if rule, ok := c.origins[n]; ok {
			return c.nodeSources[rule]
		}
	}
	return nil
}

func (c *grammarConverter) location(src core.AstNode) ast.Location {
	source := c.sourceOf(src)
	if source == nil {
		return ast.Location{}
	}
	if src == core.AstNode(c.root) {
		// The root of a single-file grammar covers the whole file, including
		// leading and trailing comments and whitespace.
		return ast.Location{Source: source, Start: 0, End: len(source.Text())}
	}
	rng := src.TextRange()
	return ast.Location{Source: source, Start: int(rng.Start), End: int(rng.End)}
}

// synthetic reports whether src was created by infix expansion.
func (c *grammarConverter) synthetic(src core.AstNode) bool {
	_, parsed := c.nodeSources[src]
	return !parsed && src != core.AstNode(c.root)
}

func (c *grammarConverter) tokenType(index int, ok bool, what string) tokens.TokenType {
	if !ok || index < 0 || index >= len(c.tts) {
		c.fail(fmt.Errorf("%s has no token type", what))
		return nil
	}
	return c.tts[index]
}

// link resolves ref in the second pass and passes the mirror of its target to
// set. A nil ref (an absent optional reference) is skipped.
func link[S core.AstNode, T ast.Node](c *grammarConverter, ref *core.Reference[S], set func(T)) {
	if ref == nil {
		return
	}
	c.links = append(c.links, func() error {
		target := ref.Ref(c.ctx)
		mirror, ok := c.nodes[core.AstNode(target)]
		if !ok {
			return fmt.Errorf("unresolved reference %q", ref.Text())
		}
		typed, ok := mirror.(T)
		if !ok {
			return fmt.Errorf("reference %q resolves to %T, want %v", ref.Text(), mirror, reflect.TypeFor[T]())
		}
		set(typed)
		return nil
	})
}

// linkAll resolves the references of a list into a slice of the same length.
func linkAll[S core.AstNode, T ast.Node](c *grammarConverter, refs []*core.Reference[S]) []T {
	if len(refs) == 0 {
		return nil
	}
	targets := make([]T, len(refs))
	for i, ref := range refs {
		link(c, ref, func(t T) { targets[i] = t })
	}
	return targets
}

// convertAll converts each item of a list, nil for an empty list.
func convertAll[S any, T any](items []S, convert func(S) T) []T {
	if len(items) == 0 {
		return nil
	}
	converted := make([]T, len(items))
	for i, item := range items {
		converted[i] = convert(item)
	}
	return converted
}

func (c *grammarConverter) grammar(g grammar.Grammar) ast.Grammar {
	n := &grammarImpl{name: g.Name()}
	c.init(n, g, nil)
	n.rules = convertAll(g.Rules(), func(r grammar.ParserRule) ast.ParserRule { return c.parserRule(r, n) })
	n.composites = convertAll(g.Composites(), func(r grammar.CompositeRule) ast.CompositeRule { return c.compositeRule(r, n) })
	n.infixRules = convertAll(g.InfixRules(), func(r grammar.InfixRule) ast.InfixRule { return c.infixRule(r, n) })
	n.terminals = convertAll(g.Terminals(), func(d grammar.TokenDecl) ast.TokenDecl { return c.tokenDecl(d, n) })
	n.tokenGroups = convertAll(g.TokenGroups(), func(tg grammar.TokenGroup) ast.TokenGroup { return c.tokenGroup(tg, n) })
	n.tokenModes = convertAll(g.TokenModes(), func(m grammar.TokenMode) ast.TokenMode { return c.tokenMode(m, n) })
	n.interfaces = convertAll(g.Interfaces(), func(i grammar.Interface) ast.Interface { return c.iface(i, n) })
	return n
}

func (c *grammarConverter) iface(i grammar.Interface, container ast.Node) ast.Interface {
	n := &interfaceImpl{name: i.Name()}
	c.init(n, i, container)
	n.extends = linkAll[grammar.Interface, ast.Interface](c, i.Extends())
	n.fields = convertAll(i.Fields(), func(f grammar.Field) ast.Field { return c.field(f, n) })
	return n
}

func (c *grammarConverter) field(f grammar.Field, container ast.Node) ast.Field {
	n := &fieldImpl{name: f.Name()}
	c.init(n, f, container)
	n.typ = c.fieldType(f.Type(), n)
	return n
}

func (c *grammarConverter) fieldType(ft grammar.FieldType, container ast.Node) ast.FieldType {
	switch ft := ft.(type) {
	case grammar.ArrayType:
		n := &arrayTypeImpl{}
		c.init(n, ft, container)
		n.internalType = c.fieldType(ft.InternalType(), n)
		return n
	case grammar.ReferenceType:
		n := &referenceTypeImpl{}
		c.init(n, ft, container)
		link(c, ft.Type(), func(t ast.Interface) { n.typ = t })
		return n
	case grammar.SimpleType:
		n := &simpleTypeImpl{}
		c.init(n, ft, container)
		link(c, ft.Type(), func(t ast.Interface) { n.typ = t })
		return n
	case grammar.PrimitiveType:
		n := &primitiveTypeImpl{typ: ast.Primitive(ft.Type())}
		c.init(n, ft, container)
		return n
	case nil:
		return nil
	default:
		c.fail(fmt.Errorf("unknown field type %T", ft))
		return nil
	}
}

func (c *grammarConverter) parserRule(r grammar.ParserRule, container ast.Node) ast.ParserRule {
	n := &parserRuleImpl{name: r.Name(), entry: r.IsEntry()}
	c.init(n, r, container)
	link(c, r.ReturnType(), func(t ast.Interface) { n.returnType = t })
	n.body = c.element(r.Body(), n)
	return n
}

func (c *grammarConverter) compositeRule(r grammar.CompositeRule, container ast.Node) ast.CompositeRule {
	n := &compositeRuleImpl{name: r.Name()}
	c.init(n, r, container)
	n.body = c.element(r.Body(), n)
	return n
}

func (c *grammarConverter) infixRule(r grammar.InfixRule, container ast.Node) ast.InfixRule {
	n := &infixRuleImpl{name: r.Name()}
	c.init(n, r, container)
	link(c, r.ReturnType(), func(t ast.Interface) { n.returnType = t })
	n.call = c.ruleCall(r.Call(), n)
	n.groups = convertAll(r.Groups(), func(pg grammar.PrecedenceGroup) ast.PrecedenceGroup {
		group := &precedenceGroupImpl{associativity: ast.Associativity(pg.Associativity())}
		c.init(group, pg, n)
		group.operators = convertAll(pg.Operators(), func(op grammar.Assignable) ast.Assignable { return c.assignable(op, group) })
		return group
	})
	// The body was synthesized by grammar.ExpandInfixRules.
	n.body = c.element(r.Body(), n)
	return n
}

// element converts a rule body element; nil stays nil.
func (c *grammarConverter) element(e grammar.Element, container ast.Node) ast.Element {
	switch e := e.(type) {
	case grammar.Assignable:
		return c.assignable(e, container)
	case grammar.Group:
		n := &groupImpl{cardinality: ast.Cardinality(e.Cardinality()), synthetic: c.synthetic(e)}
		c.init(n, e, container)
		n.elements = convertAll(e.Elements(), func(child grammar.Element) ast.Element { return c.element(child, n) })
		return n
	case grammar.Assignment:
		n := &assignmentImpl{cardinality: ast.Cardinality(e.Cardinality()), operator: ast.AssignmentOperator(e.Operator())}
		c.init(n, e, container)
		link(c, e.Property(), func(f ast.Field) { n.property = f })
		n.value = c.assignable(e.Value(), n)
		return n
	case grammar.Action:
		n := &actionImpl{cardinality: ast.Cardinality(e.Cardinality()), operator: ast.ActionOperator(e.Operator())}
		c.init(n, e, container)
		link(c, e.Type(), func(t ast.Interface) { n.typ = t })
		link(c, e.Property(), func(f ast.Field) { n.property = f })
		return n
	case nil:
		return nil
	default:
		c.fail(fmt.Errorf("unknown element %T", e))
		return nil
	}
}

// assignable converts an element that may be an assignment value; nil stays
// nil.
func (c *grammarConverter) assignable(a grammar.Assignable, container ast.Node) ast.Assignable {
	switch a := a.(type) {
	case grammar.Keyword:
		return c.keyword(a, container)
	case grammar.RuleCall:
		return c.ruleCall(a, container)
	case grammar.CrossRef:
		n := &crossRefImpl{cardinality: ast.Cardinality(a.Cardinality())}
		c.init(n, a, container)
		link(c, a.Type(), func(t ast.Interface) { n.typ = t })
		n.rule = c.ruleCall(a.Rule(), n)
		return n
	case grammar.Alternatives:
		n := &alternativesImpl{cardinality: ast.Cardinality(a.Cardinality())}
		c.init(n, a, container)
		n.alts = convertAll(a.Alts(), func(alt grammar.Element) ast.Element { return c.element(alt, n) })
		return n
	case nil:
		return nil
	default:
		c.fail(fmt.Errorf("unknown assignable %T", a))
		return nil
	}
}

// ruleCall converts a rule call; nil stays nil. A call to a token
// declaration or group takes over the token type of its target, which the
// first pass has set before the call is linked.
func (c *grammarConverter) ruleCall(rc grammar.RuleCall, container ast.Node) ast.RuleCall {
	if rc == nil {
		return nil
	}
	n := &ruleCallImpl{cardinality: ast.Cardinality(rc.Cardinality()), synthetic: c.synthetic(rc)}
	c.init(n, rc, container)
	link(c, rc.Rule(), func(r ast.AbstractRule) {
		n.rule = r
		if tr, ok := r.(ast.AbstractTokenRule); ok {
			n.tokenType = tr.TokenType()
		}
	})
	return n
}

func (c *grammarConverter) tokenDecl(d grammar.TokenDecl, container ast.Node) ast.TokenDecl {
	n := &tokenDeclImpl{name: d.Name(), modifier: tokens.Modifier(d.Modifier())}
	c.init(n, d, container)
	switch content := d.Content().(type) {
	case grammar.RegexpTokenContent:
		rc := &regexpTokenContentImpl{regexp: grammar.RegexpValue(content.Regexp())}
		c.init(rc, content, n)
		n.content = rc
	case grammar.KeywordTokenContent:
		kc := &keywordTokenContentImpl{}
		c.init(kc, content, n)
		kc.keyword = c.keyword(content.Keyword(), kc)
		n.content = kc
	default:
		c.fail(fmt.Errorf("token %s: unknown content %T", d.Name(), content))
	}
	n.command = c.command(d.Command(), n)
	index, ok := c.result.TokenDeclTokenIndex(d)
	n.tokenType = c.tokenType(index, ok, "token "+d.Name())
	return n
}

func (c *grammarConverter) keyword(k grammar.Keyword, container ast.Node) ast.Keyword {
	n := &keywordImpl{value: grammar.KeywordValue(k), cardinality: ast.Cardinality(k.Cardinality()), synthetic: c.synthetic(k)}
	c.init(n, k, container)
	index, ok := c.result.KeywordTokenIndex(k)
	n.tokenType = c.tokenType(index, ok, "keyword "+k.Value())
	return n
}

// command converts an optional mode command; nil stays nil.
func (c *grammarConverter) command(cmd grammar.TokenCommand, container ast.Node) ast.TokenCommand {
	if cmd == nil {
		return nil
	}
	n := &tokenCommandNodeImpl{typ: tokens.CommandKind(cmd.Type())}
	c.init(n, cmd, container)
	link(c, cmd.Mode(), func(t ast.TokenMode) { n.mode = t })
	return n
}

func (c *grammarConverter) tokenGroup(tg grammar.TokenGroup, container ast.Node) ast.TokenGroup {
	n := &tokenGroupImpl{name: tg.Name(), synthetic: c.synthetic(tg)}
	c.init(n, tg, container)
	n.tokenRefs = linkAll[grammar.AbstractTokenRule, ast.AbstractTokenRule](c, tg.TokenRefs())
	n.keywords = convertAll(tg.Keywords(), func(k grammar.Keyword) ast.Keyword { return c.keyword(k, n) })
	n.keywordSelectors = convertAll(tg.KeywordSelectors(), func(t *core.Token) string { return grammar.RegexpValue(t.Image) })
	index, ok := c.result.TokenGroupTokenIndex(tg)
	n.tokenType = c.tokenType(index, ok, "token group "+tg.Name())
	return n
}

func (c *grammarConverter) tokenMode(m grammar.TokenMode, container ast.Node) ast.TokenMode {
	n := &tokenModeNodeImpl{name: m.Name()}
	c.init(n, m, container)
	n.members = convertAll(m.Members(), func(member grammar.TokenModeMember) ast.TokenModeMember {
		return c.tokenModeMember(member, n)
	})
	return n
}

func (c *grammarConverter) tokenModeMember(member grammar.TokenModeMember, container ast.Node) ast.TokenModeMember {
	switch member := member.(type) {
	case grammar.TokenDeclUsage:
		n := &tokenDeclUsageImpl{}
		c.init(n, member, container)
		n.declaration = c.tokenDecl(member.Declaration(), n)
		return n
	case grammar.TokenGroupUsage:
		n := &tokenGroupUsageImpl{}
		c.init(n, member, container)
		n.group = c.tokenGroup(member.Group(), n)
		return n
	case grammar.TokenUsage:
		n := &tokenUsageImpl{modifier: tokens.Modifier(member.Modifier())}
		c.init(n, member, container)
		link(c, member.TokenRef(), func(t ast.AbstractTokenRule) { n.tokenRef = t })
		n.command = c.command(member.Command(), n)
		return n
	case grammar.KeywordUsage:
		n := &keywordUsageImpl{modifier: tokens.Modifier(member.Modifier())}
		c.init(n, member, container)
		n.keyword = c.keyword(member.Keyword(), n)
		n.command = c.command(member.Command(), n)
		return n
	case grammar.KeywordSelector:
		n := &keywordSelectorImpl{selector: grammar.RegexpValue(member.Selector())}
		c.init(n, member, container)
		return n
	default:
		c.fail(fmt.Errorf("token mode member: unknown type %T", member))
		return nil
	}
}

// tokenDeclarations maps each token type to its declaration. Declarations
// are visited in the order [TokenTypes] uses, so a keyword shared by several
// declarations maps to the one that gave the token type its name.
func (c *grammarConverter) tokenDeclarations() (map[tokens.TokenType]ast.TokenDeclaration, error) {
	decls := map[tokens.TokenType]ast.TokenDeclaration{}
	add := func(src core.AstNode, name string) error {
		decl, ok := c.nodes[src].(ast.TokenDeclaration)
		if !ok {
			return fmt.Errorf("%s was not converted", name)
		}
		tt := decl.TokenType()
		if _, taken := decls[tt]; !taken {
			decls[tt] = decl
		}
		return nil
	}
	for _, d := range c.result.TokenDecls.All {
		if err := add(d, "token "+d.Name()); err != nil {
			return nil, err
		}
	}
	for _, g := range c.result.TokenGroups.All {
		if err := add(g, "token group "+g.Name()); err != nil {
			return nil, err
		}
	}
	return decls, nil
}
