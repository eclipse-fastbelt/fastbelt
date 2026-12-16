// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"context"
	"errors"
	"fmt"

	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/types"
	"typefox.dev/fastbelt/internal/generator"
	"typefox.dev/fastbelt/internal/grammar"
)

// Types derives the types of the grammar interfaces, in declaration order.
// g and root are the grammar and its mirror, see [Grammar].
//
// The type hierarchy and fields follow the generator ([generator.AllExtends],
// [generator.AllFields]) and the rule return types [grammar.FindReturnType],
// so they match the generated Go code.
func Types(g grammar.Grammar, root ast.Grammar) ([]types.Type, error) {
	ifaces := g.Interfaces()
	rules := g.Rules()
	// root is converted from g in order, see [grammarConverter.grammar].
	if len(ifaces) != root.Interfaces().Len() || len(rules) != root.Rules().Len() {
		return nil, errors.New("grammar mirror does not match the grammar")
	}

	impls := make([]*typeImpl, len(ifaces))
	byIface := make(map[grammar.Interface]*typeImpl, len(ifaces))
	byName := make(map[string]*typeImpl, len(ifaces))
	byDecl := make(map[ast.Interface]types.Type, len(ifaces))
	fields := map[grammar.Field]*typesFieldImpl{}
	for i, iface := range ifaces {
		decl := root.Interfaces().At(i)
		if decl.Name() != iface.Name() || decl.Fields().Len() != len(iface.Fields()) {
			return nil, fmt.Errorf("interface %s does not match its mirror", iface.Name())
		}
		typ := &typeImpl{name: decl.Name(), declaration: decl}
		impls[i] = typ
		byIface[iface] = typ
		byName[typ.name] = typ
		byDecl[decl] = typ
		typ.ownFields = make([]types.Field, decl.Fields().Len())
		for j, f := range decl.Fields().All() {
			field := &typesFieldImpl{name: f.Name(), owner: typ, declaration: f}
			typ.ownFields[j] = field
			fields[iface.Fields()[j]] = field
		}
	}

	var err error
	fail := func(e error) {
		if err == nil {
			err = e
		}
	}
	for i, iface := range ifaces {
		typ := impls[i]
		for ext := range typ.declaration.Extends().Values() {
			super, ok := byDecl[ext].(*typeImpl)
			if !ok {
				fail(fmt.Errorf("interface %s extends an interface that is not part of the grammar", typ.name))
				continue
			}
			typ.extends = append(typ.extends, super)
			super.subtypes = append(super.subtypes, typ)
		}
		for _, name := range generator.AllExtends(g, iface) {
			super := byName[name]
			if super == nil {
				fail(fmt.Errorf("interface %s extends unknown interface %s", typ.name, name))
				continue
			}
			typ.allSupertypes = append(typ.allSupertypes, super)
		}
		for _, f := range generator.AllFields(iface) {
			field := fields[f]
			if field == nil {
				fail(fmt.Errorf("interface %s inherits field %s from an interface that is not part of the grammar", typ.name, f.Name()))
				continue
			}
			typ.allFields = append(typ.allFields, field)
		}
		for _, f := range typ.ownFields {
			field := f.(*typesFieldImpl)
			field.typ = fieldType(field.declaration.Type(), byDecl, func(e error) {
				fail(fmt.Errorf("field %s.%s: %w", typ.name, field.name, e))
			})
		}
	}

	ctx := context.Background()
	for i, r := range rules {
		returnType := grammar.FindReturnType(r, ctx)
		if returnType == nil {
			continue
		}
		typ := byIface[returnType]
		if typ == nil {
			fail(fmt.Errorf("rule %s returns %s, which is not part of the grammar", r.Name(), returnType.Name()))
			continue
		}
		typ.returnedBy = append(typ.returnedBy, root.Rules().At(i))
	}
	if err != nil {
		return nil, err
	}
	result := make([]types.Type, len(impls))
	for i, typ := range impls {
		result[i] = typ
	}
	return result, nil
}

// fieldType describes the field type ft; targets maps the interface mirrors
// to their types. It returns nil (a nil interface) after reporting an error
// through fail.
func fieldType(ft ast.FieldType, targets map[ast.Interface]types.Type, fail func(error)) types.FieldType {
	target := func(decl ast.Interface) types.Type {
		typ := targets[decl]
		if typ == nil {
			fail(errors.New("type is not an interface of the grammar"))
		}
		return typ
	}
	switch ft := ft.(type) {
	case ast.PrimitiveType:
		return &typesFieldTypeImpl{kind: types.KindPrimitive, primitive: ft.Type(), declaration: ft}
	case ast.SimpleType:
		return &typesFieldTypeImpl{kind: types.KindNode, target: target(ft.Type()), declaration: ft}
	case ast.ReferenceType:
		return &typesFieldTypeImpl{kind: types.KindReference, target: target(ft.Type()), declaration: ft}
	case ast.ArrayType:
		return &typesFieldTypeImpl{kind: types.KindArray, element: fieldType(ft.InternalType(), targets, fail), declaration: ft}
	default:
		fail(fmt.Errorf("unknown field type %T", ft))
		return nil
	}
}
