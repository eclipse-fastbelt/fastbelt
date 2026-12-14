// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"typefox.dev/fastbelt/cmd"
	"typefox.dev/fastbelt/cmd/pluginapi"
	"typefox.dev/fastbelt/cmd/pluginapi/ast"
	"typefox.dev/fastbelt/cmd/pluginapi/tokens"
	"typefox.dev/fastbelt/util/collections"
)

// typedNilWalker visits every artifact reachable from a root through the
// getters (exported methods without parameters and with one result) and
// records the paths of interface results that hold a nil pointer. Such a
// result is non-nil for == nil checks, although it stands for an absent link.
// It walks breadth-first, so each path is a shortest one.
type typedNilWalker struct {
	visited  map[any]bool
	queue    []step
	typedNil []string
}

// step is a value to walk and the getter path it was reached on.
type step struct {
	v    reflect.Value
	path string
}

func findTypedNils(root any, path string) []string {
	w := &typedNilWalker{visited: map[any]bool{}}
	w.queue = append(w.queue, step{reflect.ValueOf(root), path})
	for len(w.queue) > 0 {
		next := w.queue[0]
		w.queue = w.queue[1:]
		w.walk(next.v, next.path)
	}
	return w.typedNil
}

var (
	listPkgPath  = reflect.TypeFor[collections.List[any]]().PkgPath()
	locationType = reflect.TypeFor[ast.Location]()
)

// walk visits v, the dynamic value of an artifact (a pointer), a list or a
// location, and checks the values it leads to.
func (w *typedNilWalker) walk(v reflect.Value, path string) {
	if !v.IsValid() {
		return // a nil root
	}
	t := v.Type()
	switch {
	case t == locationType:
		w.check(v.FieldByName("Source"), path+".Source")
		return
	case t.PkgPath() == listPkgPath && strings.HasPrefix(t.Name(), "List["):
		n := int(v.MethodByName("Len").Call(nil)[0].Int())
		at := v.MethodByName("At")
		for i := range n {
			w.check(at.Call([]reflect.Value{reflect.ValueOf(i)})[0], fmt.Sprintf("%s.At(%d)", path, i))
		}
		return
	case t.Kind() != reflect.Pointer:
		return
	}
	if w.visited[v.Interface()] {
		return
	}
	w.visited[v.Interface()] = true
	for i := range t.NumMethod() {
		m := t.Method(i)
		if m.Type.NumIn() != 1 || m.Type.NumOut() != 1 {
			continue // takes parameters besides the receiver
		}
		w.check(v.Method(i).Call(nil)[0], path+"."+m.Name+"()")
	}
}

// check records v if it is an interface holding a nil pointer, and queues it
// for walking otherwise.
func (w *typedNilWalker) check(v reflect.Value, path string) {
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return // a true nil: an absent link
		}
		v = v.Elem()
		if v.Kind() == reflect.Pointer && v.IsNil() {
			w.typedNil = append(w.typedNil, path)
			return
		}
	}
	w.queue = append(w.queue, step{v, path})
}

// brokenMode stands in for a token mode; the embedded nil interface provides
// the sealed method set.
type brokenMode struct{ tokens.TokenMode }

// brokenCommand is a token command whose target is a nil *brokenMode wrapped
// in an interface, the mistake the walker detects.
type brokenCommand struct{ tokens.TokenCommand }

func (*brokenCommand) Kind() tokens.CommandKind { return tokens.CommandPush }
func (*brokenCommand) Target() tokens.TokenMode { var m *brokenMode; return m }

// popCommand has a true nil target.
type popCommand struct{ tokens.TokenCommand }

func (*popCommand) Kind() tokens.CommandKind { return tokens.CommandPop }
func (*popCommand) Target() tokens.TokenMode { return nil }

func TestTypedNilWalkerDetectsTypedNil(t *testing.T) {
	require.Equal(t, []string{"cmd.Target()"}, findTypedNils(&brokenCommand{}, "cmd"))
	require.Empty(t, findTypedNils(&popCommand{}, "cmd"))
}

// repoGrammars are the grammar directories of the repository and the entry
// rules of their languages, like their go:generate configurations.
var repoGrammars = []struct {
	dir     string
	entries []string
	modes   []string
}{
	{dir: "../grammar", entries: []string{"Grammar"}},
	{dir: "../../examples/arithmetics", entries: []string{"Module"}},
	{dir: "../../examples/statemachine", entries: []string{"Statemachine"}},
	{dir: "../languages/completion", entries: []string{"Root"}},
	{dir: "../languages/json", entries: []string{"Bools"}},
	{dir: "../languages/lookahead", entries: []string{"Root"}},
	{dir: "../languages/multilang", entries: []string{"Greeting", "Farewell"}, modes: []string{"GreetingMode", "FarewellMode"}},
	{dir: "../languages/token_groups", entries: []string{"Model"}},
	{dir: "../languages/token_modes", entries: []string{"Model"}},
}

// capturePlugin keeps the artifacts it is called with.
type capturePlugin struct{ artifacts pluginapi.BuildArtifacts }

func (*capturePlugin) Name() string { return "capture" }
func (p *capturePlugin) Build(artifacts pluginapi.BuildArtifacts) error {
	p.artifacts = artifacts
	return nil
}

// TestArtifactsHaveNoTypedNils builds every grammar of the repository and
// checks that no getter reachable from the artifacts returns a nil pointer
// wrapped in an interface.
func TestArtifactsHaveNoTypedNils(t *testing.T) {
	entryPattern := regexp.MustCompile(`(?m)^entry (\w+)`)
	var covered []string
	for _, g := range repoGrammars {
		t.Run(filepath.Base(g.dir), func(t *testing.T) {
			// The configured entries are all entry rules of the grammar.
			files, err := filepath.Glob(filepath.Join(g.dir, "*.fb"))
			require.NoError(t, err)
			var declared []string
			for _, file := range files {
				text, err := os.ReadFile(file)
				require.NoError(t, err)
				for _, m := range entryPattern.FindAllStringSubmatch(string(text), -1) {
					declared = append(declared, m[1])
				}
			}
			require.ElementsMatch(t, declared, g.entries)

			langs := make([]cmd.Language, len(g.entries))
			for i, entry := range g.entries {
				langs[i] = cmd.Language{Entry: entry, LanguageID: strings.ToLower(entry)}
				if g.modes != nil {
					langs[i].TokenMode = g.modes[i]
				}
			}
			plugin := &capturePlugin{}
			ctx := &cmd.BuildContext{
				Input:     g.dir,
				Output:    t.TempDir(),
				Package:   "walked",
				Languages: langs,
				Plugins:   []pluginapi.Plugin{plugin},
			}
			require.NoError(t, ctx.Build())
			a := plugin.artifacts
			require.NotNil(t, a)

			require.Empty(t, findTypedNils(a, "artifacts"))
			for tt := range a.TokenTypes().Values() {
				decl := a.TokenDeclaration(tt)
				if decl != nil {
					require.False(t, reflect.ValueOf(decl).IsNil(), "TokenDeclaration(%s) holds a nil pointer", tt.Name())
				}
			}
			covered = append(covered, files...)
		})
	}

	// Every grammar file of the repository is covered.
	var all []string
	for _, root := range []string{"../../examples", ".."} {
		require.NoError(t, filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
			if err == nil && filepath.Ext(path) == ".fb" {
				all = append(all, path)
			}
			return err
		}))
	}
	slices.Sort(all)
	slices.Sort(covered)
	require.Equal(t, all, covered)
}
