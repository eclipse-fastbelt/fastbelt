// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package grammar

import (
	"context"
	"log"
	"path"
	"strings"
	"sync"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/server"
	"typefox.dev/fastbelt/textdoc"
	"typefox.dev/fastbelt/util/collections"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
	"typefox.dev/lsp"
)

// OpenDirectoryLoader loads the directory of every grammar file the client
// opens. All .fb files of a folder form one grammar and other folders are not
// visible to it, so the files next to an opened file are all it needs. The
// grammar language server loads nothing else: it does not scan the workspace
// folders. Subdirectories are not loaded.
//
// Files are read through the registered [workspace.FileSystem]. Each
// directory is read once. The loader is also the [workspace.IncludeFilter]
// and only includes the files of loaded directories, so that the
// [server.FileEventHandler] keeps exactly those up to date.
type OpenDirectoryLoader struct {
	sc *service.Container
	// mu guards loaded.
	mu sync.Mutex
	// loaded holds the unencoded URIs of the directories that were read. A
	// deleted directory stays in it, so that it is loaded again when it is back.
	loaded collections.Set[string]
}

var _ server.InitializeParticipant = (*OpenDirectoryLoader)(nil)
var _ workspace.IncludeFilter = (*OpenDirectoryLoader)(nil)

// NewOpenDirectoryLoader creates a new [OpenDirectoryLoader]. It must be
// registered in the service container as the [workspace.IncludeFilter]; it
// then hooks into the [server.DocumentSynchronizer] during server
// initialization.
func NewOpenDirectoryLoader(sc *service.Container) *OpenDirectoryLoader {
	return &OpenDirectoryLoader{sc: sc, loaded: collections.Set[string]{}}
}

// language returns the language ID of the file at uri, if it is a grammar file.
func (l *OpenDirectoryLoader) language(uri core.URI) (string, bool) {
	selector, err := l.sc.Get[core.LanguageSelector]()
	if err != nil {
		return "", false
	}
	index, languageID := selector.Select(uri)
	return languageID, index >= 0
}

// Include implements [workspace.IncludeFilter]. It includes the grammar files
// of loaded directories, and the directories that lead to them.
func (l *OpenDirectoryLoader) Include(entry workspace.DirEntry) (bool, string) {
	if !entry.IsDir {
		languageID, ok := l.language(entry.URI)
		if !ok {
			return false, ""
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.loaded.Has(entry.URI.WithPath(path.Dir(entry.URI.Path())).StringUnencoded()), languageID
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	key := strings.TrimSuffix(entry.URI.StringUnencoded(), "/")
	for dir := range l.loaded {
		if dir == key || strings.HasPrefix(dir, key+"/") {
			return true, ""
		}
	}
	return false, ""
}

// OnServerInitialize implements [server.InitializeParticipant] by subscribing
// to opened documents.
func (l *OpenDirectoryLoader) OnServerInitialize(_ *lsp.ParamInitialize) {
	synchronizer, err := l.sc.Get[server.DocumentSynchronizer]()
	if err != nil {
		return
	}
	synchronizer.OnDidOpen(func(ctx context.Context, event *server.TextDocumentChangeEvent) {
		// The handler runs under the write lock, before the workspace is rebuilt.
		// Its context is cancelled by the next write, but nothing would load
		// the directory later, so the load must not be skipped.
		l.Load(context.WithoutCancel(ctx), core.ParseURI(string(event.Document.URI())))
	})
}

// Load loads the directory that contains the document with the given URI,
// unless it was loaded before. It must be called under
// [workspace.Lock.Write] before the build starts; the loaded documents are
// built by the next [workspace.DocumentUpdater.Update].
func (l *OpenDirectoryLoader) Load(ctx context.Context, document core.URI) {
	if !strings.HasPrefix(document.Path(), "/") {
		// Not a hierarchical URI, e.g. an untitled document: there is no directory.
		return
	}
	dir := document.WithPath(path.Dir(document.Path()))
	key := dir.StringUnencoded()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.loaded.Has(key) {
		return
	}
	if err := l.loadDirectory(ctx, dir); err != nil {
		// Keep the directory unloaded, so that the next opened document retries.
		log.Printf("failed to load directory %s: %v", key, err)
		return
	}
	l.loaded.Add(key)
}

// loadDirectory adds the grammar files directly inside dir to the workspace.
// Files that are already loaded are left unchanged, and a file that cannot be
// read is skipped.
func (l *OpenDirectoryLoader) loadDirectory(ctx context.Context, dir core.URI) error {
	fs, err := l.sc.Get[workspace.FileSystem]()
	if err != nil {
		return err
	}
	entries, err := fs.ReadDir(ctx, dir)
	if err != nil {
		return err
	}
	docs := l.sc.MustGet[workspace.DocumentManager]()
	textStore := l.sc.MustGet[textdoc.Store]()
	for _, entry := range entries {
		if entry.IsDir || docs.Has(entry.URI) {
			continue
		}
		languageID, ok := l.language(entry.URI)
		if !ok {
			continue
		}
		content, err := fs.ReadFile(ctx, entry.URI)
		if err != nil {
			log.Printf("failed to read file %s: %v", entry.URI.String(), err)
			continue
		}
		textDoc := textdoc.NewFile(entry.URI.DocumentURI(), languageID, 0, string(content))
		textStore.AddFile(textDoc)
		docs.Set(core.NewDocument(textDoc))
	}
	return nil
}
