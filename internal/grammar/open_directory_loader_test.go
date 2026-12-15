// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package grammar

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/server"
	"typefox.dev/fastbelt/textdoc"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
	"typefox.dev/lsp"
)

// createLoaderServices creates the grammar language server services on top of
// the given file system, with an [OpenDirectoryLoader] registered.
func createLoaderServices(fs workspace.FileSystem) *service.Container {
	sc := service.NewContainer()
	sc.Put(fs)
	SetupServices(sc)
	sc.Put(NewOpenDirectoryLoader(sc))
	// There is no client connection to publish diagnostics to.
	sc.Put(server.NewNoopDiagnosticsPublisher())
	server.SetupDefaultServices(sc)
	sc.Seal()
	return sc
}

func TestOpenDirectoryLoaderLoadsSiblingsOfOpenedDocument(t *testing.T) {
	vfs := workspace.NewVirtualFileSystemProvider()
	opened := core.ParseURI("file:///grammar/a.fb")
	sibling := core.ParseURI("file:///grammar/b.fb")
	late := core.ParseURI("file:///grammar/late.fb")
	other := core.ParseURI("file:///grammar/c.other")
	nested := core.ParseURI("file:///grammar/sub/d.fb")
	outside := core.ParseURI("file:///elsewhere/e.fb")
	for _, uri := range []core.URI{opened, sibling, other, nested, outside} {
		require.NoError(t, vfs.WriteFile(uri, []byte("grammar OnDisk;")))
	}
	fs := workspace.NewDefaultFileSystem()
	fs.RegisterProvider("file", vfs)
	sc := createLoaderServices(fs)
	languageServer := sc.MustGet[lsp.Server]()
	ctx := context.Background()
	_, err := languageServer.Initialize(ctx, &lsp.ParamInitialize{})
	require.NoError(t, err)

	lock := sc.MustGet[workspace.Lock]()
	open := func(uri core.URI) {
		t.Helper()
		require.NoError(t, languageServer.DidOpen(ctx, &lsp.DidOpenTextDocumentParams{
			TextDocument: lsp.TextDocumentItem{URI: uri.DocumentURI(), LanguageID: "fastbelt", Version: 1, Text: "grammar InEditor;"},
		}))
		// Wait for the write that runs the handlers and the build.
		require.NoError(t, lock.Read(ctx, func(context.Context) {}))
	}
	open(opened)

	documents := sc.MustGet[workspace.DocumentManager]()
	store := sc.MustGet[textdoc.Store]()
	require.True(t, documents.Has(sibling), "sibling was not loaded")
	assert.Equal(t, "grammar OnDisk;", documents.Get(sibling).TextDoc.Text(nil))
	assert.Equal(t, "fastbelt", documents.Get(sibling).TextDoc.LanguageID())
	assert.NotNil(t, store.GetFile(sibling.DocumentURI()))
	assert.True(t, documents.Get(sibling).State().IsComplete(), "sibling was not built")
	assert.False(t, documents.Has(other), "file of another language was loaded")
	assert.False(t, documents.Has(nested), "subdirectory was loaded")
	assert.False(t, documents.Has(outside), "other directory was loaded")
	// The editor content of the opened document wins over the file.
	assert.Equal(t, "grammar InEditor;", documents.Get(opened).TextDoc.Text(nil))

	// A directory is read only once.
	require.NoError(t, vfs.WriteFile(late, []byte("grammar OnDisk;")))
	open(sibling)
	assert.False(t, documents.Has(late))

	// Documents without a directory are ignored.
	open(core.ParseURI("untitled:Untitled-1"))
	open(outside)
	assert.True(t, documents.Has(outside))
}

func TestOpenDirectoryLoaderRetriesFailedDirectory(t *testing.T) {
	vfs := workspace.NewVirtualFileSystemProvider()
	fs := workspace.NewDefaultFileSystem()
	fs.RegisterProvider("file", vfs)
	sc := createLoaderServices(fs)
	loader := NewOpenDirectoryLoader(sc)
	file := core.ParseURI("file:///grammar/a.fb")
	ctx := context.Background()
	// The directory does not exist yet.
	loader.Load(ctx, file)
	require.NoError(t, vfs.WriteFile(file, []byte("grammar Test;")))
	loader.Load(ctx, file)
	assert.True(t, sc.MustGet[workspace.DocumentManager]().Has(file))
}
