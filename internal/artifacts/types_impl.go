// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/types"
	"typefox.dev/fastbelt/util/collections"
)

// Implementations of the interfaces in [types]. Links to other artifacts are
// stored as interface values, so that an absent link is a nil interface.

var (
	_ types.Type      = (*typeImpl)(nil)
	_ types.Field     = (*typesFieldImpl)(nil)
	_ types.FieldType = (*typesFieldTypeImpl)(nil)
)

type typeImpl struct {
	types.TypeSeal
	name          string
	declaration   ast.Interface
	extends       []types.Type
	allSupertypes []types.Type
	subtypes      []types.Type
	ownFields     []types.Field
	allFields     []types.Field
	returnedBy    []ast.ParserRule
}

func (t *typeImpl) Name() string                          { return t.name }
func (t *typeImpl) Declaration() ast.Interface            { return t.declaration }
func (t *typeImpl) Extends() collections.List[types.Type] { return collections.NewList(t.extends) }
func (t *typeImpl) AllSupertypes() collections.List[types.Type] {
	return collections.NewList(t.allSupertypes)
}
func (t *typeImpl) Subtypes() collections.List[types.Type]   { return collections.NewList(t.subtypes) }
func (t *typeImpl) OwnFields() collections.List[types.Field] { return collections.NewList(t.ownFields) }
func (t *typeImpl) AllFields() collections.List[types.Field] { return collections.NewList(t.allFields) }
func (t *typeImpl) ReturnedBy() collections.List[ast.ParserRule] {
	return collections.NewList(t.returnedBy)
}

// typesFieldImpl implements [types.Field]; fieldImpl implements [ast.Field].
type typesFieldImpl struct {
	types.FieldSeal
	name        string
	owner       types.Type
	typ         types.FieldType
	declaration ast.Field
}

func (f *typesFieldImpl) Name() string           { return f.name }
func (f *typesFieldImpl) Owner() types.Type      { return f.owner }
func (f *typesFieldImpl) Type() types.FieldType  { return f.typ }
func (f *typesFieldImpl) Declaration() ast.Field { return f.declaration }

// typesFieldTypeImpl implements [types.FieldType].
type typesFieldTypeImpl struct {
	types.FieldTypeSeal
	kind        types.FieldTypeKind
	primitive   ast.Primitive
	target      types.Type
	element     types.FieldType
	declaration ast.FieldType
}

func (f *typesFieldTypeImpl) Kind() types.FieldTypeKind  { return f.kind }
func (f *typesFieldTypeImpl) Primitive() ast.Primitive   { return f.primitive }
func (f *typesFieldTypeImpl) Target() types.Type         { return f.target }
func (f *typesFieldTypeImpl) Element() types.FieldType   { return f.element }
func (f *typesFieldTypeImpl) Declaration() ast.FieldType { return f.declaration }
