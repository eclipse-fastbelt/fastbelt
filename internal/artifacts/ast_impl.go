// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/util/collections"
)

// Implementations of the node interfaces in [ast]. Each embeds its seal and
// [nodeImpl]. Links to other nodes are stored as interface values, so that
// an absent link is a nil interface.

// nodeImpl holds the container and location every node has.
type nodeImpl struct {
	container ast.Node
	location  ast.Location
}

func (n *nodeImpl) Container() ast.Node    { return n.container }
func (n *nodeImpl) Location() ast.Location { return n.location }

// initNode sets the container and location; see [grammarConverter.init].
func (n *nodeImpl) initNode(container ast.Node, location ast.Location) {
	n.container = container
	n.location = location
}

var (
	_ ast.Grammar             = (*grammarImpl)(nil)
	_ ast.Interface           = (*interfaceImpl)(nil)
	_ ast.Field               = (*fieldImpl)(nil)
	_ ast.ArrayType           = (*arrayTypeImpl)(nil)
	_ ast.ReferenceType       = (*referenceTypeImpl)(nil)
	_ ast.SimpleType          = (*simpleTypeImpl)(nil)
	_ ast.PrimitiveType       = (*primitiveTypeImpl)(nil)
	_ ast.ParserRule          = (*parserRuleImpl)(nil)
	_ ast.CompositeRule       = (*compositeRuleImpl)(nil)
	_ ast.InfixRule           = (*infixRuleImpl)(nil)
	_ ast.PrecedenceGroup     = (*precedenceGroupImpl)(nil)
	_ ast.Alternatives        = (*alternativesImpl)(nil)
	_ ast.Group               = (*groupImpl)(nil)
	_ ast.Assignment          = (*assignmentImpl)(nil)
	_ ast.CrossRef            = (*crossRefImpl)(nil)
	_ ast.RuleCall            = (*ruleCallImpl)(nil)
	_ ast.Action              = (*actionImpl)(nil)
	_ ast.Keyword             = (*keywordImpl)(nil)
	_ ast.TokenDecl           = (*tokenDeclImpl)(nil)
	_ ast.TokenGroup          = (*tokenGroupImpl)(nil)
	_ ast.RegexpTokenContent  = (*regexpTokenContentImpl)(nil)
	_ ast.KeywordTokenContent = (*keywordTokenContentImpl)(nil)
	_ ast.TokenCommand        = (*tokenCommandNodeImpl)(nil)
	_ ast.TokenMode           = (*tokenModeNodeImpl)(nil)
	_ ast.TokenDeclUsage      = (*tokenDeclUsageImpl)(nil)
	_ ast.TokenGroupUsage     = (*tokenGroupUsageImpl)(nil)
	_ ast.TokenUsage          = (*tokenUsageImpl)(nil)
	_ ast.KeywordUsage        = (*keywordUsageImpl)(nil)
	_ ast.KeywordSelector     = (*keywordSelectorImpl)(nil)
)

type grammarImpl struct {
	ast.GrammarSeal
	nodeImpl
	name        string
	rules       []ast.ParserRule
	composites  []ast.CompositeRule
	infixRules  []ast.InfixRule
	terminals   []ast.TokenDecl
	tokenGroups []ast.TokenGroup
	tokenModes  []ast.TokenMode
	interfaces  []ast.Interface
}

func (g *grammarImpl) Name() string                            { return g.name }
func (g *grammarImpl) Rules() collections.List[ast.ParserRule] { return collections.NewList(g.rules) }
func (g *grammarImpl) Composites() collections.List[ast.CompositeRule] {
	return collections.NewList(g.composites)
}
func (g *grammarImpl) InfixRules() collections.List[ast.InfixRule] {
	return collections.NewList(g.infixRules)
}
func (g *grammarImpl) Terminals() collections.List[ast.TokenDecl] {
	return collections.NewList(g.terminals)
}
func (g *grammarImpl) TokenGroups() collections.List[ast.TokenGroup] {
	return collections.NewList(g.tokenGroups)
}
func (g *grammarImpl) TokenModes() collections.List[ast.TokenMode] {
	return collections.NewList(g.tokenModes)
}
func (g *grammarImpl) Interfaces() collections.List[ast.Interface] {
	return collections.NewList(g.interfaces)
}

type interfaceImpl struct {
	ast.InterfaceSeal
	nodeImpl
	name    string
	extends []ast.Interface
	fields  []ast.Field
}

func (i *interfaceImpl) Name() string { return i.name }
func (i *interfaceImpl) Extends() collections.List[ast.Interface] {
	return collections.NewList(i.extends)
}
func (i *interfaceImpl) Fields() collections.List[ast.Field] { return collections.NewList(i.fields) }

type fieldImpl struct {
	ast.FieldSeal
	nodeImpl
	name string
	typ  ast.FieldType
}

func (f *fieldImpl) Name() string        { return f.name }
func (f *fieldImpl) Type() ast.FieldType { return f.typ }

type arrayTypeImpl struct {
	ast.ArrayTypeSeal
	nodeImpl
	internalType ast.FieldType
}

func (a *arrayTypeImpl) InternalType() ast.FieldType { return a.internalType }

type referenceTypeImpl struct {
	ast.ReferenceTypeSeal
	nodeImpl
	typ ast.Interface
}

func (r *referenceTypeImpl) Type() ast.Interface { return r.typ }

type simpleTypeImpl struct {
	ast.SimpleTypeSeal
	nodeImpl
	typ ast.Interface
}

func (s *simpleTypeImpl) Type() ast.Interface { return s.typ }

type primitiveTypeImpl struct {
	ast.PrimitiveTypeSeal
	nodeImpl
	typ ast.Primitive
}

func (p *primitiveTypeImpl) Type() ast.Primitive { return p.typ }

type parserRuleImpl struct {
	ast.ParserRuleSeal
	nodeImpl
	name       string
	entry      bool
	returnType ast.Interface
	body       ast.Element
}

func (p *parserRuleImpl) Name() string              { return p.name }
func (p *parserRuleImpl) Entry() bool               { return p.entry }
func (p *parserRuleImpl) ReturnType() ast.Interface { return p.returnType }
func (p *parserRuleImpl) Body() ast.Element         { return p.body }

type compositeRuleImpl struct {
	ast.CompositeRuleSeal
	nodeImpl
	name string
	body ast.Element
}

func (c *compositeRuleImpl) Name() string      { return c.name }
func (c *compositeRuleImpl) Body() ast.Element { return c.body }

type infixRuleImpl struct {
	ast.InfixRuleSeal
	nodeImpl
	name       string
	returnType ast.Interface
	call       ast.RuleCall
	groups     []ast.PrecedenceGroup
	body       ast.Element
}

func (i *infixRuleImpl) Name() string              { return i.name }
func (i *infixRuleImpl) ReturnType() ast.Interface { return i.returnType }
func (i *infixRuleImpl) Call() ast.RuleCall        { return i.call }
func (i *infixRuleImpl) Groups() collections.List[ast.PrecedenceGroup] {
	return collections.NewList(i.groups)
}
func (i *infixRuleImpl) Body() ast.Element { return i.body }

type precedenceGroupImpl struct {
	ast.PrecedenceGroupSeal
	nodeImpl
	associativity ast.Associativity
	operators     []ast.Assignable
}

func (p *precedenceGroupImpl) Associativity() ast.Associativity { return p.associativity }
func (p *precedenceGroupImpl) Operators() collections.List[ast.Assignable] {
	return collections.NewList(p.operators)
}

type alternativesImpl struct {
	ast.AlternativesSeal
	nodeImpl
	cardinality ast.Cardinality
	alts        []ast.Element
}

func (a *alternativesImpl) Cardinality() ast.Cardinality        { return a.cardinality }
func (a *alternativesImpl) Alts() collections.List[ast.Element] { return collections.NewList(a.alts) }

type groupImpl struct {
	ast.GroupSeal
	nodeImpl
	cardinality ast.Cardinality
	elements    []ast.Element
	synthetic   bool
}

func (g *groupImpl) Cardinality() ast.Cardinality            { return g.cardinality }
func (g *groupImpl) Elements() collections.List[ast.Element] { return collections.NewList(g.elements) }
func (g *groupImpl) Synthetic() bool                         { return g.synthetic }

type assignmentImpl struct {
	ast.AssignmentSeal
	nodeImpl
	cardinality ast.Cardinality
	property    ast.Field
	operator    ast.AssignmentOperator
	value       ast.Assignable
}

func (a *assignmentImpl) Cardinality() ast.Cardinality     { return a.cardinality }
func (a *assignmentImpl) Property() ast.Field              { return a.property }
func (a *assignmentImpl) Operator() ast.AssignmentOperator { return a.operator }
func (a *assignmentImpl) Value() ast.Assignable            { return a.value }

type crossRefImpl struct {
	ast.CrossRefSeal
	nodeImpl
	cardinality ast.Cardinality
	typ         ast.Interface
	rule        ast.RuleCall
}

func (c *crossRefImpl) Cardinality() ast.Cardinality { return c.cardinality }
func (c *crossRefImpl) Type() ast.Interface          { return c.typ }
func (c *crossRefImpl) Rule() ast.RuleCall           { return c.rule }

type ruleCallImpl struct {
	ast.RuleCallSeal
	nodeImpl
	cardinality ast.Cardinality
	rule        ast.AbstractRule
	tokenType   tokens.TokenType
	synthetic   bool
}

func (r *ruleCallImpl) Cardinality() ast.Cardinality { return r.cardinality }
func (r *ruleCallImpl) Rule() ast.AbstractRule       { return r.rule }
func (r *ruleCallImpl) TokenType() tokens.TokenType  { return r.tokenType }
func (r *ruleCallImpl) Synthetic() bool              { return r.synthetic }

type actionImpl struct {
	ast.ActionSeal
	nodeImpl
	cardinality ast.Cardinality
	typ         ast.Interface
	operator    ast.ActionOperator
	property    ast.Field
}

func (a *actionImpl) Cardinality() ast.Cardinality { return a.cardinality }
func (a *actionImpl) Type() ast.Interface          { return a.typ }
func (a *actionImpl) Operator() ast.ActionOperator { return a.operator }
func (a *actionImpl) Property() ast.Field          { return a.property }

type keywordImpl struct {
	ast.KeywordSeal
	nodeImpl
	cardinality ast.Cardinality
	value       string
	tokenType   tokens.TokenType
	synthetic   bool
}

func (k *keywordImpl) Cardinality() ast.Cardinality { return k.cardinality }
func (k *keywordImpl) Value() string                { return k.value }
func (k *keywordImpl) TokenType() tokens.TokenType  { return k.tokenType }
func (k *keywordImpl) Synthetic() bool              { return k.synthetic }

type tokenDeclImpl struct {
	ast.TokenDeclSeal
	nodeImpl
	name      string
	modifier  tokens.Modifier
	content   ast.TokenContent
	command   ast.TokenCommand
	tokenType tokens.TokenType
}

func (t *tokenDeclImpl) Name() string                { return t.name }
func (t *tokenDeclImpl) Modifier() tokens.Modifier   { return t.modifier }
func (t *tokenDeclImpl) Content() ast.TokenContent   { return t.content }
func (t *tokenDeclImpl) Command() ast.TokenCommand   { return t.command }
func (t *tokenDeclImpl) TokenType() tokens.TokenType { return t.tokenType }

type tokenGroupImpl struct {
	ast.TokenGroupSeal
	nodeImpl
	name             string
	tokenRefs        []ast.AbstractTokenRule
	keywords         []ast.Keyword
	keywordSelectors []string
	tokenType        tokens.TokenType
	synthetic        bool
}

func (t *tokenGroupImpl) Name() string { return t.name }
func (t *tokenGroupImpl) TokenRefs() collections.List[ast.AbstractTokenRule] {
	return collections.NewList(t.tokenRefs)
}
func (t *tokenGroupImpl) Keywords() collections.List[ast.Keyword] {
	return collections.NewList(t.keywords)
}
func (t *tokenGroupImpl) KeywordSelectors() collections.List[string] {
	return collections.NewList(t.keywordSelectors)
}
func (t *tokenGroupImpl) TokenType() tokens.TokenType { return t.tokenType }
func (t *tokenGroupImpl) Synthetic() bool             { return t.synthetic }

type regexpTokenContentImpl struct {
	ast.RegexpTokenContentSeal
	nodeImpl
	regexp string
}

func (r *regexpTokenContentImpl) Regexp() string { return r.regexp }

type keywordTokenContentImpl struct {
	ast.KeywordTokenContentSeal
	nodeImpl
	keyword ast.Keyword
}

func (k *keywordTokenContentImpl) Keyword() ast.Keyword { return k.keyword }

type tokenCommandNodeImpl struct {
	ast.TokenCommandSeal
	nodeImpl
	typ  tokens.CommandKind
	mode ast.TokenMode
}

func (t *tokenCommandNodeImpl) Type() tokens.CommandKind { return t.typ }
func (t *tokenCommandNodeImpl) Mode() ast.TokenMode      { return t.mode }

type tokenModeNodeImpl struct {
	ast.TokenModeSeal
	nodeImpl
	name    string
	members []ast.TokenModeMember
}

func (t *tokenModeNodeImpl) Name() string { return t.name }
func (t *tokenModeNodeImpl) Members() collections.List[ast.TokenModeMember] {
	return collections.NewList(t.members)
}

type tokenDeclUsageImpl struct {
	ast.TokenDeclUsageSeal
	nodeImpl
	declaration ast.TokenDecl
}

func (t *tokenDeclUsageImpl) Declaration() ast.TokenDecl { return t.declaration }

type tokenGroupUsageImpl struct {
	ast.TokenGroupUsageSeal
	nodeImpl
	group ast.TokenGroup
}

func (t *tokenGroupUsageImpl) Group() ast.TokenGroup { return t.group }

type tokenUsageImpl struct {
	ast.TokenUsageSeal
	nodeImpl
	modifier tokens.Modifier
	tokenRef ast.AbstractTokenRule
	command  ast.TokenCommand
}

func (t *tokenUsageImpl) Modifier() tokens.Modifier       { return t.modifier }
func (t *tokenUsageImpl) TokenRef() ast.AbstractTokenRule { return t.tokenRef }
func (t *tokenUsageImpl) Command() ast.TokenCommand       { return t.command }

type keywordUsageImpl struct {
	ast.KeywordUsageSeal
	nodeImpl
	modifier tokens.Modifier
	keyword  ast.Keyword
	command  ast.TokenCommand
}

func (k *keywordUsageImpl) Modifier() tokens.Modifier { return k.modifier }
func (k *keywordUsageImpl) Keyword() ast.Keyword      { return k.keyword }
func (k *keywordUsageImpl) Command() ast.TokenCommand { return k.command }

type keywordSelectorImpl struct {
	ast.KeywordSelectorSeal
	nodeImpl
	selector string
}

func (k *keywordSelectorImpl) Selector() string { return k.selector }
