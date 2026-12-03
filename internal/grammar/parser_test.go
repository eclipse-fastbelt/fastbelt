package grammar

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/test"
)

func TestOptionalSemicolonBetweenParserRules(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
		interface Foo { Name string }
		interface Bar { Name string }
		A: Name=ID
		B: Name=ID
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.Rules(), 2)
	assert.Equal(t, "A", g.Rules()[0].Name())
	assert.Equal(t, "B", g.Rules()[1].Name())
}

func TestOptionalSemicolonBetweenCompositeRules(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
		composite A: ID
		composite B: ID
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.Composites(), 2)
	assert.Equal(t, "A", g.Composites()[0].Name())
	assert.Equal(t, "B", g.Composites()[1].Name())
}

func TestOptionalSemicolonCompositeBeforeParserRule(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
		interface Foo { Name string }
		composite A: ID
		B: Name=ID
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.Composites(), 1)
	require.Len(t, g.Rules(), 1)
	assert.Equal(t, "B", g.Rules()[0].Name())
}

func TestOptionalSemicolonAfterStarBeforeReturnsRule(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
		interface Expression {}
		interface BinaryExpression extends Expression {
			Left Expression
			Operator string
			Right Expression
		}
		Addition returns Expression:
			Multiplication ({BinaryExpression.Left=current} Operator=("+" | "-") Right=Multiplication)*
		Multiplication returns Expression:
			PrimaryExpression
		PrimaryExpression returns Expression:
			Number=ID
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.Rules(), 3)
	assert.Equal(t, "Addition", g.Rules()[0].Name())
	assert.Equal(t, "Multiplication", g.Rules()[1].Name())
}

const infixInterfaces = `
	interface Expression { Value string }
	interface BinaryExpression extends Expression {
		Left Expression
		Operator string
		Right Expression
	}
	PrimaryExpression returns Expression: Value=ID
`

func TestInfixRule(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
	` + infixInterfaces + `
		infix BinaryExpression on PrimaryExpression:
			"%"
			> "^"
			> "*" | "/"
			> "+" | "-"
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.InfixRules(), 1)
	rule := g.InfixRules()[0]
	assert.Equal(t, "BinaryExpression", rule.Name())
	assert.Equal(t, "PrimaryExpression", rule.Call().Rule().Ref(doc.Ctx()).Name())
	assert.Nil(t, rule.ReturnType())
	require.Len(t, rule.Groups(), 4)
	require.Len(t, rule.Groups()[2].Operators(), 2)
	assert.Equal(t, "", rule.Groups()[2].Associativity())
	assert.Equal(t, `"*"`, rule.Groups()[2].Operators()[0].(Keyword).Value())
	assert.Equal(t, `"/"`, rule.Groups()[2].Operators()[1].(Keyword).Value())
}

func TestInfixRuleReturnsAndAssociativity(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
	` + infixInterfaces + `
		infix BinaryExpression on PrimaryExpression returns Expression:
			"*" | "/"
			> "+" | "-"
			> right "="
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.InfixRules(), 1)
	rule := g.InfixRules()[0]
	assert.Equal(t, "Expression", rule.ReturnType().Ref(doc.Ctx()).Name())
	require.Len(t, rule.Groups(), 3)
	assert.Equal(t, "", rule.Groups()[0].Associativity())
	assert.Equal(t, "right", rule.Groups()[2].Associativity())
	require.Len(t, rule.Groups()[2].Operators(), 1)
	assert.Equal(t, `"="`, rule.Groups()[2].Operators()[0].(Keyword).Value())
}

func TestInfixRuleTokenOperators(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
	` + infixInterfaces + `
		token group MulOp { "*" "/" }
		token POW: /\^+/;
		infix BinaryExpression on PrimaryExpression:
			POW
			> MulOp
			> left "+" | "-"
	` + commonTokens)
	doc.AssertNoParseErrors()
	doc.AssertNoLinkingErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.InfixRules(), 1)
	rule := g.InfixRules()[0]
	require.Len(t, rule.Groups(), 3)
	pow := rule.Groups()[0].Operators()[0].(RuleCall)
	assert.Equal(t, "POW", pow.Rule().Ref(doc.Ctx()).Name())
	mul := rule.Groups()[1].Operators()[0].(RuleCall)
	assert.Equal(t, "MulOp", mul.Rule().Ref(doc.Ctx()).Name())
	assert.Equal(t, "left", rule.Groups()[2].Associativity())
	require.Len(t, rule.Groups()[2].Operators(), 2)
}

func TestOptionalSemicolonStarRuleBeforePlainRule(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse(`
		grammar Test;
		interface Foo { Name string }
		interface Bar { Names []string }
		A: Names+=ID*
		B: Name=ID
	` + commonTokens)
	doc.AssertNoParseErrors()
	g := doc.Document.Root.(Grammar)
	require.Len(t, g.Rules(), 2)
	assert.Equal(t, "B", g.Rules()[1].Name())
}

// An LL(1) decision lists its expected tokens sorted by name, like the ATN
// simulator does, not in the order of the alternatives.
func TestNoViableAlternativeListsExpectedTokensByName(t *testing.T) {
	f := test.New(t, CreateServices())
	for _, tc := range []struct{ src, msg string }{
		{
			"grammar X;\ninterface A { f ; }",
			"No viable alternative at input ';', expected one of: '*', 'ID', '[', 'bool', 'composite', 'string'.",
		},
		{
			"grammar X;\nA: B=;",
			"No viable alternative at input ';', expected one of: '(', 'ID', 'StringLiteral', '['.",
		},
		{
			// Alternatives nested in an assignment: Type=("push"|"pop"|"mode")
			"grammar X;\ntoken A: /a/ -> ;",
			"No viable alternative at input ';', expected one of: 'mode', 'pop', 'push'.",
		},
		{
			// Alternatives nested in an assignment inside an optional group:
			// ("." Property=[Field:ID] Operator=("+=" | "=") "current")?
			"grammar X;\nA: {Foo.Bar current};",
			"No viable alternative at input 'current', expected one of: '+=', '='.",
		},
		{
			"grammar X;\nA: {Foo.Bar};",
			"No viable alternative at input '}', expected one of: '+=', '='.",
		},
		{
			// "?=" is an assignment operator, but not an action operator: each
			// decision reports its own alternatives.
			"grammar X;\nA: {Foo.Bar ?= current};",
			"No viable alternative at input '?=', expected one of: '+=', '='.",
		},
		{
			// An absent optional assignment (Associativity=("left" | "right")?)
			// is not an error by itself; the next mandatory element reports.
			"grammar X;\ninfix B on P: ;",
			"No viable alternative at input ';', expected one of: 'ID', 'StringLiteral'.",
		},
		{
			"grammar X;\ninfix B on P: left ;",
			"No viable alternative at input ';', expected one of: 'ID', 'StringLiteral'.",
		},
	} {
		doc := f.Parse(tc.src)
		require.Len(t, doc.Document.ParserErrors, 1, tc.src)
		assert.Equal(t, tc.msg, doc.Document.ParserErrors[0].Msg, tc.src)
	}
}

// The no-viable-alternative error of an assignment's alternatives is reported
// on the offending token.
func TestAssignmentAlternativesErrorPosition(t *testing.T) {
	f := test.New(t, CreateServices())
	src := "grammar X;\ntoken A: /a/ -> ;"
	doc := f.Parse(src)
	require.Len(t, doc.Document.ParserErrors, 1)
	token := doc.Document.ParserErrors[0].Token
	require.NotNil(t, token)
	assert.Equal(t, ";", token.Image)
	assert.Equal(t, ";", src[token.Range.Start:token.Range.End])
}

// A failed assignment alternative leaves the property unset and does not keep
// the parser from recovering at the next declaration.
func TestAssignmentAlternativesErrorRecovers(t *testing.T) {
	f := test.New(t, CreateServices())
	doc := f.Parse("grammar X;\ntoken A: /a/ -> ;\ntoken B: /b/ -> pop;")
	require.Len(t, doc.Document.ParserErrors, 1)
	a := test.MustFindNamedNode[TokenDecl](doc, "A")
	b := test.MustFindNamedNode[TokenDecl](doc, "B")
	require.NotNil(t, a.Command())
	assert.Equal(t, "", a.Command().Type())
	assert.Nil(t, a.Command().TypeToken())
	require.NotNil(t, b.Command())
	assert.Equal(t, "pop", b.Command().Type())
}

// Every alternative of an assignment stores the keyword it matched.
func TestAssignmentAlternativesStoreMatchedKeyword(t *testing.T) {
	f := test.New(t, CreateServices())

	t.Run("TokenCommand.Type", func(t *testing.T) {
		for _, command := range []string{"push", "pop", "mode"} {
			doc := f.Parse("grammar X;\ntoken A: /a/ -> " + command + ";")
			doc.AssertNoParseErrors()
			token := test.MustFindNamedNode[TokenDecl](doc, "A")
			require.NotNil(t, token.Command(), command)
			assert.Equal(t, command, token.Command().Type())
		}
	})

	t.Run("PrimitiveType.Type", func(t *testing.T) {
		for _, primitive := range []string{"string", "bool", "composite"} {
			doc := f.Parse("grammar X;\ninterface A { F " + primitive + " }")
			doc.AssertNoParseErrors()
			field := test.MustFindNamedNode[Field](doc, "F")
			fieldType, ok := field.Type().(PrimitiveType)
			require.True(t, ok, primitive)
			assert.Equal(t, primitive, fieldType.Type())
		}
	})

	t.Run("Assignment.Operator", func(t *testing.T) {
		doc := f.Parse("grammar X;\nA: B+=ID C=ID D?=ID;")
		doc.AssertNoParseErrors()
		var operators []string
		for node := range core.AllNodes(doc.Document.Root) {
			if assignment, ok := node.(Assignment); ok {
				operators = append(operators, assignment.Operator())
			}
		}
		assert.Equal(t, []string{"+=", "=", "?="}, operators)
	})

	t.Run("Action.Operator", func(t *testing.T) {
		doc := f.Parse("grammar X;\nA: {Foo.Bar+=current} {Foo.Bar=current} {Foo};")
		doc.AssertNoParseErrors()
		var operators []string
		for node := range core.AllNodes(doc.Document.Root) {
			if action, ok := node.(Action); ok {
				operators = append(operators, action.Operator())
			}
		}
		// The operator sits in an optional group: the last action has none.
		assert.Equal(t, []string{"+=", "=", ""}, operators)
	})

	t.Run("PrecedenceGroup.Associativity", func(t *testing.T) {
		doc := f.Parse("grammar X;\ninfix B on P: left \"*\" > right \"=\" > \"+\";")
		doc.AssertNoParseErrors()
		g := doc.Document.Root.(Grammar)
		require.Len(t, g.InfixRules(), 1)
		var associativities []string
		for _, group := range g.InfixRules()[0].Groups() {
			associativities = append(associativities, group.Associativity())
		}
		assert.Equal(t, []string{"left", "right", ""}, associativities)
	})
}
