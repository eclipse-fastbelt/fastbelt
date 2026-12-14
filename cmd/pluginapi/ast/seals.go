// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package ast

// The interfaces of this package are sealed: each has an unexported marker
// method, so that only types embedding the matching seal implement it. A
// node type embeds exactly one seal, such as [KeywordSeal], which provides
// the marker methods of the node type, of [Node] and of all unions the node
// type belongs to ([Element] and [Assignable] for a keyword). Since no two
// interfaces share all their marker methods, a type switch over nodes picks
// the right case in any order.
//
// The seals are embedded by Fastbelt's implementations of the artifacts; they
// are not meant for use by plugins.

// Markers provide one unexported marker method each; seals combine them.

type (
	nodeMarker                       struct{}
	elementMarker                    struct{}
	assignableMarker                 struct{}
	fieldTypeMarker                  struct{}
	abstractRuleMarker               struct{}
	abstractRuleWithBodyMarker       struct{}
	abstractRuleWithReturnTypeMarker struct{}
	abstractTokenRuleMarker          struct{}
	tokenDeclarationMarker           struct{}
	tokenContentMarker               struct{}
	tokenModeMemberMarker            struct{}
	grammarMarker                    struct{}
	interfaceMarker                  struct{}
	fieldMarker                      struct{}
	arrayTypeMarker                  struct{}
	referenceTypeMarker              struct{}
	simpleTypeMarker                 struct{}
	primitiveTypeMarker              struct{}
	parserRuleMarker                 struct{}
	compositeRuleMarker              struct{}
	infixRuleMarker                  struct{}
	precedenceGroupMarker            struct{}
	alternativesMarker               struct{}
	groupMarker                      struct{}
	assignmentMarker                 struct{}
	crossRefMarker                   struct{}
	ruleCallMarker                   struct{}
	actionMarker                     struct{}
	keywordMarker                    struct{}
	tokenDeclMarker                  struct{}
	tokenGroupMarker                 struct{}
	regexpTokenContentMarker         struct{}
	keywordTokenContentMarker        struct{}
	tokenCommandMarker               struct{}
	tokenModeMarker                  struct{}
	tokenDeclUsageMarker             struct{}
	tokenGroupUsageMarker            struct{}
	tokenUsageMarker                 struct{}
	keywordUsageMarker               struct{}
	keywordSelectorMarker            struct{}
	sourceFileMarker                 struct{}
)

func (nodeMarker) isNode()                                             {}
func (elementMarker) isElement()                                       {}
func (assignableMarker) isAssignable()                                 {}
func (fieldTypeMarker) isFieldType()                                   {}
func (abstractRuleMarker) isAbstractRule()                             {}
func (abstractRuleWithBodyMarker) isAbstractRuleWithBody()             {}
func (abstractRuleWithReturnTypeMarker) isAbstractRuleWithReturnType() {}
func (abstractTokenRuleMarker) isAbstractTokenRule()                   {}
func (tokenDeclarationMarker) isTokenDeclaration()                     {}
func (tokenContentMarker) isTokenContent()                             {}
func (tokenModeMemberMarker) isTokenModeMember()                       {}
func (grammarMarker) isGrammar()                                       {}
func (interfaceMarker) isInterface()                                   {}
func (fieldMarker) isField()                                           {}
func (arrayTypeMarker) isArrayType()                                   {}
func (referenceTypeMarker) isReferenceType()                           {}
func (simpleTypeMarker) isSimpleType()                                 {}
func (primitiveTypeMarker) isPrimitiveType()                           {}
func (parserRuleMarker) isParserRule()                                 {}
func (compositeRuleMarker) isCompositeRule()                           {}
func (infixRuleMarker) isInfixRule()                                   {}
func (precedenceGroupMarker) isPrecedenceGroup()                       {}
func (alternativesMarker) isAlternatives()                             {}
func (groupMarker) isGroup()                                           {}
func (assignmentMarker) isAssignment()                                 {}
func (crossRefMarker) isCrossRef()                                     {}
func (ruleCallMarker) isRuleCall()                                     {}
func (actionMarker) isAction()                                         {}
func (keywordMarker) isKeyword()                                       {}
func (tokenDeclMarker) isTokenDecl()                                   {}
func (tokenGroupMarker) isTokenGroup()                                 {}
func (regexpTokenContentMarker) isRegexpTokenContent()                 {}
func (keywordTokenContentMarker) isKeywordTokenContent()               {}
func (tokenCommandMarker) isTokenCommand()                             {}
func (tokenModeMarker) isTokenMode()                                   {}
func (tokenDeclUsageMarker) isTokenDeclUsage()                         {}
func (tokenGroupUsageMarker) isTokenGroupUsage()                       {}
func (tokenUsageMarker) isTokenUsage()                                 {}
func (keywordUsageMarker) isKeywordUsage()                             {}
func (keywordSelectorMarker) isKeywordSelector()                       {}
func (sourceFileMarker) isSourceFile()                                 {}

// GrammarSeal is embedded by the implementations of [Grammar]. It is not meant for
// use by plugins.
type GrammarSeal struct {
	nodeMarker
	grammarMarker
}

// InterfaceSeal is embedded by the implementations of [Interface]. It is not meant for
// use by plugins.
type InterfaceSeal struct {
	nodeMarker
	interfaceMarker
}

// FieldSeal is embedded by the implementations of [Field]. It is not meant for
// use by plugins.
type FieldSeal struct {
	nodeMarker
	fieldMarker
}

// ArrayTypeSeal is embedded by the implementations of [ArrayType]. It is not meant for
// use by plugins.
type ArrayTypeSeal struct {
	nodeMarker
	fieldTypeMarker
	arrayTypeMarker
}

// ReferenceTypeSeal is embedded by the implementations of [ReferenceType]. It is not meant for
// use by plugins.
type ReferenceTypeSeal struct {
	nodeMarker
	fieldTypeMarker
	referenceTypeMarker
}

// SimpleTypeSeal is embedded by the implementations of [SimpleType]. It is not meant for
// use by plugins.
type SimpleTypeSeal struct {
	nodeMarker
	fieldTypeMarker
	simpleTypeMarker
}

// PrimitiveTypeSeal is embedded by the implementations of [PrimitiveType]. It is not meant for
// use by plugins.
type PrimitiveTypeSeal struct {
	nodeMarker
	fieldTypeMarker
	primitiveTypeMarker
}

// ParserRuleSeal is embedded by the implementations of [ParserRule]. It is not meant for
// use by plugins.
type ParserRuleSeal struct {
	nodeMarker
	abstractRuleMarker
	abstractRuleWithBodyMarker
	abstractRuleWithReturnTypeMarker
	parserRuleMarker
}

// CompositeRuleSeal is embedded by the implementations of [CompositeRule]. It is not meant for
// use by plugins.
type CompositeRuleSeal struct {
	nodeMarker
	abstractRuleMarker
	abstractRuleWithBodyMarker
	compositeRuleMarker
}

// InfixRuleSeal is embedded by the implementations of [InfixRule]. It is not meant for
// use by plugins.
type InfixRuleSeal struct {
	nodeMarker
	abstractRuleMarker
	abstractRuleWithBodyMarker
	abstractRuleWithReturnTypeMarker
	infixRuleMarker
}

// PrecedenceGroupSeal is embedded by the implementations of [PrecedenceGroup]. It is not meant for
// use by plugins.
type PrecedenceGroupSeal struct {
	nodeMarker
	precedenceGroupMarker
}

// AlternativesSeal is embedded by the implementations of [Alternatives]. It is not meant for
// use by plugins.
type AlternativesSeal struct {
	nodeMarker
	elementMarker
	assignableMarker
	alternativesMarker
}

// GroupSeal is embedded by the implementations of [Group]. It is not meant for
// use by plugins.
type GroupSeal struct {
	nodeMarker
	elementMarker
	groupMarker
}

// AssignmentSeal is embedded by the implementations of [Assignment]. It is not meant for
// use by plugins.
type AssignmentSeal struct {
	nodeMarker
	elementMarker
	assignmentMarker
}

// CrossRefSeal is embedded by the implementations of [CrossRef]. It is not meant for
// use by plugins.
type CrossRefSeal struct {
	nodeMarker
	elementMarker
	assignableMarker
	crossRefMarker
}

// RuleCallSeal is embedded by the implementations of [RuleCall]. It is not meant for
// use by plugins.
type RuleCallSeal struct {
	nodeMarker
	elementMarker
	assignableMarker
	ruleCallMarker
}

// ActionSeal is embedded by the implementations of [Action]. It is not meant for
// use by plugins.
type ActionSeal struct {
	nodeMarker
	elementMarker
	actionMarker
}

// KeywordSeal is embedded by the implementations of [Keyword]. It is not meant for
// use by plugins.
type KeywordSeal struct {
	nodeMarker
	elementMarker
	assignableMarker
	keywordMarker
}

// TokenDeclSeal is embedded by the implementations of [TokenDecl]. It is not meant for
// use by plugins.
type TokenDeclSeal struct {
	nodeMarker
	abstractRuleMarker
	abstractTokenRuleMarker
	tokenDeclarationMarker
	tokenDeclMarker
}

// TokenGroupSeal is embedded by the implementations of [TokenGroup]. It is not meant for
// use by plugins.
type TokenGroupSeal struct {
	nodeMarker
	abstractRuleMarker
	abstractTokenRuleMarker
	tokenDeclarationMarker
	tokenGroupMarker
}

// RegexpTokenContentSeal is embedded by the implementations of [RegexpTokenContent]. It is not meant for
// use by plugins.
type RegexpTokenContentSeal struct {
	nodeMarker
	tokenContentMarker
	regexpTokenContentMarker
}

// KeywordTokenContentSeal is embedded by the implementations of [KeywordTokenContent]. It is not meant for
// use by plugins.
type KeywordTokenContentSeal struct {
	nodeMarker
	tokenContentMarker
	keywordTokenContentMarker
}

// TokenCommandSeal is embedded by the implementations of [TokenCommand]. It is not meant for
// use by plugins.
type TokenCommandSeal struct {
	nodeMarker
	tokenCommandMarker
}

// TokenModeSeal is embedded by the implementations of [TokenMode]. It is not meant for
// use by plugins.
type TokenModeSeal struct {
	nodeMarker
	tokenModeMarker
}

// TokenDeclUsageSeal is embedded by the implementations of [TokenDeclUsage]. It is not meant for
// use by plugins.
type TokenDeclUsageSeal struct {
	nodeMarker
	tokenModeMemberMarker
	tokenDeclUsageMarker
}

// TokenGroupUsageSeal is embedded by the implementations of [TokenGroupUsage]. It is not meant for
// use by plugins.
type TokenGroupUsageSeal struct {
	nodeMarker
	tokenModeMemberMarker
	tokenGroupUsageMarker
}

// TokenUsageSeal is embedded by the implementations of [TokenUsage]. It is not meant for
// use by plugins.
type TokenUsageSeal struct {
	nodeMarker
	tokenModeMemberMarker
	tokenUsageMarker
}

// KeywordUsageSeal is embedded by the implementations of [KeywordUsage]. It is not meant for
// use by plugins.
type KeywordUsageSeal struct {
	nodeMarker
	tokenModeMemberMarker
	keywordUsageMarker
}

// KeywordSelectorSeal is embedded by the implementations of [KeywordSelector]. It is not meant for
// use by plugins.
type KeywordSelectorSeal struct {
	nodeMarker
	tokenModeMemberMarker
	keywordSelectorMarker
}

// SourceFileSeal is embedded by the implementations of [SourceFile]. It is not
// meant for use by plugins.
type SourceFileSeal struct{ sourceFileMarker }
