// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package ast

import "typefox.dev/fastbelt/util/collections"

// Grammar is the root of the AST: the merged grammar of all .fb files of the
// build, after infix expansion.
//
// Its Location is zero (Source == nil) if the grammar was merged from
// several files, and covers the whole file for a single-file grammar.
type Grammar interface {
	Node
	isGrammar()

	// Name returns the grammar name. All files of a build declare the same
	// name.
	Name() string
	// Rules returns the parser rules.
	Rules() collections.List[ParserRule]
	// Composites returns the composite rules.
	Composites() collections.List[CompositeRule]
	// InfixRules returns the infix rules.
	InfixRules() collections.List[InfixRule]
	// Terminals returns the top-level token declarations. Token
	// declarations inside token modes are members of the modes, see
	// [TokenDeclUsage].
	Terminals() collections.List[TokenDecl]
	// TokenGroups returns the top-level token groups, including the
	// synthetic operator groups of infix rules. Token groups inside token
	// modes are members of the modes, see [TokenGroupUsage].
	TokenGroups() collections.List[TokenGroup]
	// TokenModes returns the declared token modes. See
	// [typefox.dev/fastbelt/cmd/pluginapi.BuildArtifacts] for the modes the
	// generated lexer actually runs.
	TokenModes() collections.List[TokenMode]
	// Interfaces returns the declared interfaces.
	Interfaces() collections.List[Interface]
}

// Interface is an interface declaration: interface Name extends ... { ... }.
type Interface interface {
	Node
	isInterface()

	Name() string
	// Extends returns the direct super interfaces, in declared order.
	Extends() collections.List[Interface]
	// Fields returns the own fields, in declared order.
	Fields() collections.List[Field]
}

// Field is a field of an [Interface].
type Field interface {
	Node
	isField()

	Name() string
	Type() FieldType
}

// FieldType is the type of a [Field]: an [ArrayType], [ReferenceType],
// [SimpleType] or [PrimitiveType].
type FieldType interface {
	Node
	isFieldType()
}

// ArrayType is a list type: []InternalType.
type ArrayType interface {
	FieldType
	isArrayType()

	InternalType() FieldType
}

// ReferenceType is a cross-reference type: *Type.
type ReferenceType interface {
	FieldType
	isReferenceType()

	Type() Interface
}

// SimpleType is a contained node type: Type.
type SimpleType interface {
	FieldType
	isSimpleType()

	Type() Interface
}

// Primitive is the type name of a [PrimitiveType].
type Primitive string

const (
	PrimitiveString    Primitive = "string"
	PrimitiveBool      Primitive = "bool"
	PrimitiveComposite Primitive = "composite"
)

// PrimitiveType is a primitive type such as string.
type PrimitiveType interface {
	FieldType
	isPrimitiveType()

	Type() Primitive
}

// AbstractRule is any named rule: a [ParserRule], [CompositeRule],
// [InfixRule], [TokenDecl] or [TokenGroup].
type AbstractRule interface {
	Node
	isAbstractRule()

	Name() string
}

// AbstractRuleWithBody is a rule with a body: a [ParserRule],
// [CompositeRule] or [InfixRule].
type AbstractRuleWithBody interface {
	AbstractRule
	isAbstractRuleWithBody()

	// Body returns the rule body.
	Body() Element
}

// AbstractRuleWithReturnType is a rule with an optional return type: a
// [ParserRule] or [InfixRule].
type AbstractRuleWithReturnType interface {
	AbstractRuleWithBody
	isAbstractRuleWithReturnType()

	// ReturnType returns the declared return type, or nil if there is none.
	ReturnType() Interface
}

// ParserRule is a parser rule: entry Name returns ReturnType: Body.
type ParserRule interface {
	AbstractRuleWithReturnType
	isParserRule()

	// Entry reports whether the rule is marked with the entry keyword.
	Entry() bool
}
