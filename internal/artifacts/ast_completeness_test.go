// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/test"
	"typefox.dev/fastbelt/util/collections"
)

// astMirrorTypes lists the pluginapi/ast types that mirror a grammar
// interface, keyed by their name, which must equal the interface name.
var astMirrorTypes = typesByName(
	reflect.TypeFor[ast.Grammar](),
	reflect.TypeFor[ast.Interface](),
	reflect.TypeFor[ast.Field](),
	reflect.TypeFor[ast.FieldType](),
	reflect.TypeFor[ast.ArrayType](),
	reflect.TypeFor[ast.ReferenceType](),
	reflect.TypeFor[ast.SimpleType](),
	reflect.TypeFor[ast.PrimitiveType](),
	reflect.TypeFor[ast.AbstractRule](),
	reflect.TypeFor[ast.AbstractRuleWithBody](),
	reflect.TypeFor[ast.AbstractRuleWithReturnType](),
	reflect.TypeFor[ast.ParserRule](),
	reflect.TypeFor[ast.AbstractTokenRule](),
	reflect.TypeFor[ast.TokenDecl](),
	reflect.TypeFor[ast.TokenContent](),
	reflect.TypeFor[ast.RegexpTokenContent](),
	reflect.TypeFor[ast.KeywordTokenContent](),
	reflect.TypeFor[ast.TokenCommand](),
	reflect.TypeFor[ast.TokenGroup](),
	reflect.TypeFor[ast.TokenMode](),
	reflect.TypeFor[ast.TokenModeMember](),
	reflect.TypeFor[ast.TokenDeclUsage](),
	reflect.TypeFor[ast.TokenGroupUsage](),
	reflect.TypeFor[ast.TokenUsage](),
	reflect.TypeFor[ast.KeywordUsage](),
	reflect.TypeFor[ast.KeywordSelector](),
	reflect.TypeFor[ast.Element](),
	reflect.TypeFor[ast.Alternatives](),
	reflect.TypeFor[ast.Group](),
	reflect.TypeFor[ast.Keyword](),
	reflect.TypeFor[ast.Assignment](),
	reflect.TypeFor[ast.Assignable](),
	reflect.TypeFor[ast.CrossRef](),
	reflect.TypeFor[ast.RuleCall](),
	reflect.TypeFor[ast.Action](),
	reflect.TypeFor[ast.CompositeRule](),
	reflect.TypeFor[ast.InfixRule](),
	reflect.TypeFor[ast.PrecedenceGroup](),
)

func typesByName(types ...reflect.Type) map[string]reflect.Type {
	byName := make(map[string]reflect.Type, len(types))
	for _, t := range types {
		byName[t.Name()] = t
	}
	return byName
}

// grammarInterfaces parses grammar.fb and returns its interfaces by name.
func grammarInterfaces(t *testing.T) map[string]grammar.Interface {
	t.Helper()
	text, err := os.ReadFile("../grammar/grammar.fb")
	require.NoError(t, err)
	doc := test.New(t, grammar.CreateServices()).Parse(string(text)).AssertNoErrors()
	g := doc.Document.Root.(grammar.Grammar)
	ifaces := map[string]grammar.Interface{}
	for _, iface := range g.Interfaces() {
		ifaces[iface.Name()] = iface
	}
	return ifaces
}

// allFields returns the own and inherited fields of iface.
func allFields(t *testing.T, iface grammar.Interface) []grammar.Field {
	t.Helper()
	fields := append([]grammar.Field{}, iface.Fields()...)
	for _, ext := range iface.Extends() {
		super := ext.Ref(t.Context())
		require.NotNil(t, super, "%s extends unresolved %s", iface.Name(), ext.Text())
		fields = append(fields, allFields(t, super)...)
	}
	return fields
}

// isSubtype reports whether sub transitively extends super.
func isSubtype(t *testing.T, sub, super grammar.Interface) bool {
	for _, ext := range sub.Extends() {
		if s := ext.Ref(t.Context()); s == super || isSubtype(t, s, super) {
			return true
		}
	}
	return false
}

// TestASTMirrorIsComplete checks that pluginapi/ast mirrors every interface
// and field of grammar.fb: every grammar interface as a Go interface
// embedding ast.Node, with a getter of the same name and a matching kind for
// each own and inherited grammar field, and implemented by the mirrors of
// all its (non-abstract) subtypes.
func TestASTMirrorIsComplete(t *testing.T) {
	ifaces := grammarInterfaces(t)
	extended := map[grammar.Interface]bool{}
	for _, iface := range ifaces {
		for _, ext := range iface.Extends() {
			extended[ext.Ref(t.Context())] = true
		}
	}
	nodeType := reflect.TypeFor[ast.Node]()

	for name, iface := range ifaces {
		goType, ok := astMirrorTypes[name]
		require.True(t, ok, "grammar interface %s has no counterpart in pluginapi/ast", name)
		require.Equal(t, reflect.Interface, goType.Kind(), "%s must be a Go interface", name)
		require.True(t, goType.Implements(nodeType), "%s must embed ast.Node", name)

		if extended[iface] {
			for subName, sub := range ifaces {
				if extended[sub] || !isSubtype(t, sub, iface) {
					continue
				}
				subType := astMirrorTypes[subName]
				require.NotNil(t, subType, "grammar interface %s has no counterpart in pluginapi/ast", subName)
				require.True(t, subType.Implements(goType), "%s must implement %s", subName, name)
			}
		}

		for _, field := range allFields(t, iface) {
			key := name + "." + field.Name()
			method, ok := goType.MethodByName(field.Name())
			require.True(t, ok, "%s has no getter %s", name, field.Name())
			require.True(t, method.IsExported(), "%s must be exported", key)
			require.Equal(t, 0, method.Type.NumIn(), "%s must have no parameters", key)
			require.Equal(t, 1, method.Type.NumOut(), "%s must have one result", key)
			requireFieldKind(t, key, field.Type(), method.Type.Out(0))
		}
	}
}

// requireFieldKind checks that a getter result type matches a grammar field
// type: arrays are collections.List values, references and contained nodes
// the mirror interfaces, primitives strings or bools.
func requireFieldKind(t *testing.T, key string, fieldType grammar.FieldType, goType reflect.Type) {
	t.Helper()
	switch ft := fieldType.(type) {
	case grammar.ArrayType:
		listType := reflect.TypeFor[collections.List[any]]()
		require.Equal(t, listType.PkgPath(), goType.PkgPath(), "%s must be a collections.List", key)
		require.True(t, strings.HasPrefix(goType.Name(), "List["), "%s must be a collections.List", key)
		at, ok := goType.MethodByName("At")
		require.True(t, ok, "%s must be a collections.List", key)
		requireFieldKind(t, key+"[]", ft.InternalType(), at.Type.Out(0))
	case grammar.PrimitiveType:
		want := reflect.String
		if ft.Type() == "bool" {
			want = reflect.Bool
		}
		require.Equal(t, want, goType.Kind(), "%s must be a %s", key, want)
	case grammar.ReferenceType:
		requireNodeKind(t, key, ft.Type().Ref(t.Context()).Name(), goType)
	case grammar.SimpleType:
		requireNodeKind(t, key, ft.Type().Ref(t.Context()).Name(), goType)
	default:
		t.Fatalf("%s: unknown field type %T", key, fieldType)
	}
}

func requireNodeKind(t *testing.T, key, target string, goType reflect.Type) {
	t.Helper()
	want, ok := astMirrorTypes[target]
	require.True(t, ok, "%s: target %s has no counterpart in pluginapi/ast", key, target)
	require.Equal(t, want, goType, "%s must have type %s", key, target)
}

// concreteMirrorTypes lists the node interfaces that the implementations
// provide (as opposed to unions).
var concreteMirrorTypes = []reflect.Type{
	reflect.TypeFor[ast.Grammar](),
	reflect.TypeFor[ast.Interface](),
	reflect.TypeFor[ast.Field](),
	reflect.TypeFor[ast.ArrayType](),
	reflect.TypeFor[ast.ReferenceType](),
	reflect.TypeFor[ast.SimpleType](),
	reflect.TypeFor[ast.PrimitiveType](),
	reflect.TypeFor[ast.ParserRule](),
	reflect.TypeFor[ast.TokenDecl](),
	reflect.TypeFor[ast.RegexpTokenContent](),
	reflect.TypeFor[ast.KeywordTokenContent](),
	reflect.TypeFor[ast.TokenCommand](),
	reflect.TypeFor[ast.TokenGroup](),
	reflect.TypeFor[ast.TokenMode](),
	reflect.TypeFor[ast.TokenDeclUsage](),
	reflect.TypeFor[ast.TokenGroupUsage](),
	reflect.TypeFor[ast.TokenUsage](),
	reflect.TypeFor[ast.KeywordUsage](),
	reflect.TypeFor[ast.KeywordSelector](),
	reflect.TypeFor[ast.Alternatives](),
	reflect.TypeFor[ast.Group](),
	reflect.TypeFor[ast.Keyword](),
	reflect.TypeFor[ast.Assignment](),
	reflect.TypeFor[ast.CrossRef](),
	reflect.TypeFor[ast.RuleCall](),
	reflect.TypeFor[ast.Action](),
	reflect.TypeFor[ast.CompositeRule](),
	reflect.TypeFor[ast.InfixRule](),
	reflect.TypeFor[ast.PrecedenceGroup](),
}

// TestASTConcreteInterfacesAreDistinct checks the sealing: no concrete node
// interface implements another one, so a type switch over nodes picks the
// right case regardless of the order of its cases. Without the marker
// methods, ParserRule would implement CompositeRule, for example.
func TestASTConcreteInterfacesAreDistinct(t *testing.T) {
	for _, a := range concreteMirrorTypes {
		for _, b := range concreteMirrorTypes {
			if a != b {
				require.False(t, a.Implements(b), "%s must not implement %s", a.Name(), b.Name())
			}
		}
	}
}

// TestASTTypeSwitchIgnoresCaseOrder switches over the rules of a grammar with
// the cases in an order where a method-set superset would show up: a parser
// rule has every getter of a composite rule.
func TestASTTypeSwitchIgnoresCaseOrder(t *testing.T) {
	g := grammarOfFile(t, "../../examples/arithmetics/arithmetics.fb").root
	kinds := map[string]int{}
	visit := func(r ast.AbstractRule) {
		switch r.(type) {
		case ast.CompositeRule:
			kinds["composite"]++
		case ast.AbstractTokenRule:
			kinds["token"]++
		case ast.ParserRule:
			kinds["parser"]++
		case ast.InfixRule:
			kinds["infix"]++
		default:
			t.Fatalf("unexpected rule %T", r)
		}
	}
	for r := range g.Rules().Values() {
		visit(r)
	}
	for r := range g.InfixRules().Values() {
		visit(r)
	}
	for r := range g.Terminals().Values() {
		visit(r)
	}
	require.Equal(t, map[string]int{
		"parser": g.Rules().Len(),
		"infix":  g.InfixRules().Len(),
		"token":  g.Terminals().Len(),
	}, kinds)
}
