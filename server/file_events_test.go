// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/textdoc"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
	"typefox.dev/lsp"
)

// fileEventFixture sends file events for the workspace folder file:///ws of an
// in-memory file system, in which *.txt files belong to the language "txt".
type fileEventFixture struct {
	t       *testing.T
	sc      *service.Container
	updater *mockDocumentUpdater
	files   *workspace.VirtualFileSystemProvider
	store   textdoc.Store
	handler FileEventHandler
}

func newFileEventFixture(t *testing.T) *fileEventFixture {
	files := workspace.NewVirtualFileSystemProvider()
	fileSystem := workspace.NewDefaultFileSystem()
	fileSystem.RegisterProvider(core.FileScheme, files)

	sc := service.NewContainer()
	sc.Put[workspace.FileSystem](fileSystem)
	// The workspace counts as loaded, so that irrelevant events are dropped.
	sc.Put(workspace.NewNoopInitializer())
	sc.Put[core.LanguageSelector](workspace.NewDefaultLanguageSelector(sc,
		workspace.NewDocumentMatcherWithPatterns("txt", "**/*.txt")))
	textdoc.SetupDefaultServices(sc)
	workspace.SetupDefaultServices(sc)
	SetupDefaultServices(sc)
	updater := &mockDocumentUpdater{}
	sc.Override[workspace.DocumentUpdater](updater)
	sc.Seal()
	updater.lock = sc.MustGet[workspace.Lock]()
	sc.MustGet[*WorkspaceFolders]().Value = []lsp.WorkspaceFolder{{URI: "file:///ws", Name: "ws"}}
	return &fileEventFixture{
		t: t, sc: sc, updater: updater, files: files,
		store:   sc.MustGet[textdoc.Store](),
		handler: sc.MustGet[FileEventHandler](),
	}
}

// write creates or replaces a file in the file system.
func (f *fileEventFixture) write(uri, content string) {
	f.t.Helper()
	if err := f.files.WriteFile(core.ParseURI(uri), []byte(content)); err != nil {
		f.t.Fatal(err)
	}
}

// load creates a file and adds it to the workspace, as the initializer does.
func (f *fileEventFixture) load(uri, content string) {
	f.t.Helper()
	f.write(uri, content)
	file := textdoc.NewFile(uri, "txt", 0, content)
	f.store.AddFile(file)
	f.sc.MustGet[workspace.DocumentManager]().Set(core.NewDocument(file))
}

// remove deletes a file or folder from the file system.
func (f *fileEventFixture) remove(uri string) {
	f.t.Helper()
	if err := f.files.Delete(core.ParseURI(uri)); err != nil {
		f.t.Fatal(err)
	}
}

// watched sends a workspace/didChangeWatchedFiles notification and returns
// the sorted URIs of the changed and deleted documents of the resulting
// update. ok is false if the event did not update the workspace.
func (f *fileEventFixture) watched(kind lsp.FileChangeType, uris ...string) (changed, deleted []string, ok bool) {
	f.t.Helper()
	params := &lsp.DidChangeWatchedFilesParams{}
	for _, uri := range uris {
		params.Changes = append(params.Changes, lsp.FileEvent{URI: lsp.DocumentURI(uri), Type: kind})
	}
	f.updater.reset()
	f.handler.DidChangeWatchedFiles(context.Background(), params)
	return f.lastUpdate()
}

func (f *fileEventFixture) lastUpdate() (changed, deleted []string, ok bool) {
	f.t.Helper()
	calls := f.updater.getUpdateCalls()
	if len(calls) == 0 {
		return nil, nil, false
	}
	if len(calls) > 1 {
		f.t.Fatalf("expected at most 1 update call, got %d", len(calls))
	}
	for _, handle := range calls[0].changed {
		changed = append(changed, string(handle.URI()))
	}
	for _, uri := range calls[0].deleted {
		deleted = append(deleted, string(uri.DocumentURI()))
	}
	slices.Sort(changed)
	slices.Sort(deleted)
	return changed, deleted, true
}

func expectURIs(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("expected %s documents %v, got %v", what, want, got)
	}
}

func TestFileEvents_CreatedFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.write("file:///ws/a.txt", "content")

	changed, deleted, _ := f.watched(lsp.Created, "file:///ws/a.txt")

	expectURIs(t, "changed", changed, "file:///ws/a.txt")
	expectURIs(t, "deleted", deleted)
	file := f.store.GetFile("file:///ws/a.txt")
	if file == nil || file.Text(nil) != "content" || file.LanguageID() != "txt" {
		t.Errorf("expected the file to be stored with its content and language, got %v", file)
	}
}

func TestFileEvents_ChangedFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/a.txt", "old")
	f.write("file:///ws/a.txt", "new")

	changed, _, _ := f.watched(lsp.Changed, "file:///ws/a.txt")
	expectURIs(t, "changed", changed, "file:///ws/a.txt")
	if file := f.store.GetFile("file:///ws/a.txt"); file.Text(nil) != "new" {
		t.Errorf("expected the stored file to have the new content, got %q", file.Text(nil))
	}

	// The same content again, for example reported through the other channel.
	changed, deleted, _ := f.watched(lsp.Changed, "file:///ws/a.txt")
	expectURIs(t, "changed", changed)
	expectURIs(t, "deleted", deleted)
}

func TestFileEvents_DeletedFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/a.txt", "content")
	f.load("file:///ws/b.txt", "content")
	f.remove("file:///ws/a.txt")

	changed, deleted, _ := f.watched(lsp.Deleted, "file:///ws/a.txt")

	expectURIs(t, "changed", changed)
	expectURIs(t, "deleted", deleted, "file:///ws/a.txt")
	if f.store.GetFile("file:///ws/a.txt") != nil {
		t.Error("deleted file should have been removed from the store")
	}

	// Once the updater removed the document, the same event from the other
	// channel does not update the workspace again.
	f.sc.MustGet[workspace.DocumentManager]().Delete(core.ParseURI("file:///ws/a.txt"))
	f.updater.reset()
	f.handler.DidDeleteFiles(context.Background(), &lsp.DeleteFilesParams{
		Files: []lsp.FileDelete{{URI: "file:///ws/a.txt"}},
	})
	if _, _, ok := f.lastUpdate(); ok {
		t.Error("a repeated delete event should not update the workspace")
	}
}

// A changed event for a file that is gone removes the document: the delete
// event may arrive later, or not at all.
func TestFileEvents_ChangedFileThatIsGone(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/a.txt", "content")
	f.remove("file:///ws/a.txt")

	changed, deleted, _ := f.watched(lsp.Changed, "file:///ws/a.txt")

	expectURIs(t, "changed", changed)
	expectURIs(t, "deleted", deleted, "file:///ws/a.txt")
}

// Deleting a folder is reported for the folder only.
func TestFileEvents_DeletedFolder(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/dir/a.txt", "content")
	f.load("file:///ws/dir/sub/b.txt", "content")
	f.load("file:///ws/dir2/c.txt", "content") // shares the prefix, but is another folder
	f.remove("file:///ws/dir")

	_, deleted, _ := f.watched(lsp.Deleted, "file:///ws/dir/")

	expectURIs(t, "deleted", deleted, "file:///ws/dir/a.txt", "file:///ws/dir/sub/b.txt")
	if f.store.GetFile("file:///ws/dir2/c.txt") == nil {
		t.Error("file of the other folder should be kept")
	}
}

// A folder may be deleted before the update that manages its files has run.
func TestFileEvents_DeletedFolderOfUnmanagedFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.store.AddFile(textdoc.NewFile("file:///ws/dir/a.txt", "txt", 0, "content"))

	if _, _, ok := f.watched(lsp.Deleted, "file:///ws/dir"); !ok {
		t.Error("the delete event should update the workspace")
	}
	if f.store.GetFile("file:///ws/dir/a.txt") != nil {
		t.Error("file of the deleted folder should have been removed from the store")
	}
}

// Creating a folder with content is reported for the folder only.
func TestFileEvents_CreatedFolder(t *testing.T) {
	f := newFileEventFixture(t)
	f.write("file:///ws/dir/a.txt", "content")
	f.write("file:///ws/dir/sub/b.txt", "content")
	f.write("file:///ws/dir/other.md", "content")
	f.write("file:///ws/dir/.hidden/c.txt", "content")

	f.updater.reset()
	f.handler.DidCreateFiles(context.Background(), &lsp.CreateFilesParams{
		Files: []lsp.FileCreate{{URI: "file:///ws/dir"}},
	})
	changed, deleted, _ := f.lastUpdate()

	expectURIs(t, "changed", changed, "file:///ws/dir/a.txt", "file:///ws/dir/sub/b.txt")
	expectURIs(t, "deleted", deleted)
}

// A folder whose name matches a language is still loaded as a folder.
func TestFileEvents_CreatedFolderNamedLikeFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.write("file:///ws/dir.txt/a.txt", "content")

	changed, _, _ := f.watched(lsp.Created, "file:///ws/dir.txt")

	expectURIs(t, "changed", changed, "file:///ws/dir.txt/a.txt")
}

// A workspace folder inside an excluded folder of another one loads its files.
func TestFileEvents_NestedWorkspaceFolder(t *testing.T) {
	f := newFileEventFixture(t)
	folders := f.sc.MustGet[*WorkspaceFolders]()
	folders.Value = append(folders.Value, lsp.WorkspaceFolder{URI: "file:///ws/.hidden/sub", Name: "sub"})
	f.write("file:///ws/.hidden/sub/a.txt", "content")
	f.write("file:///ws/.hidden/b.txt", "content")

	changed, _, _ := f.watched(lsp.Created, "file:///ws/.hidden/sub/a.txt", "file:///ws/.hidden/b.txt")

	expectURIs(t, "changed", changed, "file:///ws/.hidden/sub/a.txt")
}

func TestFileEvents_RenamedFile(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/old.txt", "content")
	f.remove("file:///ws/old.txt")
	f.write("file:///ws/new.txt", "content")

	f.updater.reset()
	f.handler.DidRenameFiles(context.Background(), &lsp.RenameFilesParams{
		Files: []lsp.FileRename{{OldURI: "file:///ws/old.txt", NewURI: "file:///ws/new.txt"}},
	})
	changed, deleted, _ := f.lastUpdate()

	expectURIs(t, "changed", changed, "file:///ws/new.txt")
	expectURIs(t, "deleted", deleted, "file:///ws/old.txt")
}

// A file that is deleted and created again in one batch is kept, whatever the
// order of the events.
func TestFileEvents_DeletedAndCreatedInOneBatch(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/a.txt", "old")
	f.write("file:///ws/a.txt", "new")

	f.updater.reset()
	f.handler.DidChangeWatchedFiles(context.Background(), &lsp.DidChangeWatchedFilesParams{Changes: []lsp.FileEvent{
		{URI: "file:///ws/a.txt", Type: lsp.Created},
		{URI: "file:///ws/a.txt", Type: lsp.Deleted},
	}})
	changed, deleted, _ := f.lastUpdate()

	expectURIs(t, "changed", changed, "file:///ws/a.txt")
	expectURIs(t, "deleted", deleted)
}

// Events for files that do not belong to the workspace must not acquire the
// write lock, which would cancel a running build.
func TestFileEvents_IrrelevantEventsDoNotUpdate(t *testing.T) {
	f := newFileEventFixture(t)
	f.load("file:///ws/a.txt", "content")
	f.write("file:///ws/other.md", "content")
	f.write("file:///ws/.git/b.txt", "content")
	f.write("file:///ws/dir/.hidden/sub/c.txt", "content")

	for _, kind := range []lsp.FileChangeType{lsp.Created, lsp.Changed, lsp.Deleted} {
		for _, uri := range []string{
			"file:///ws/other.md",
			"file:///ws/.git/b.txt",
			"file:///ws/.git",
			"file:///ws/dir/.hidden/sub/c.txt",
			"file:///ws/dir/.hidden/sub",
			"file:///ws/missing",
		} {
			if changed, deleted, ok := f.watched(kind, uri); ok {
				t.Errorf("event %d for %s updated the workspace: changed %v, deleted %v", kind, uri, changed, deleted)
			}
		}
	}
}

// The editor content of an open document takes precedence over the file.
func TestFileEvents_OpenDocument(t *testing.T) {
	f := newFileEventFixture(t)
	uri := "file:///ws/a.txt"
	f.load(uri, "old")
	f.store.AddOverlay(textdoc.NewOverlay(uri, "txt", 1, "edited"))

	f.write(uri, "new")
	changed, deleted, _ := f.watched(lsp.Changed, uri)
	expectURIs(t, "changed", changed)
	expectURIs(t, "deleted", deleted)
	if file := f.store.GetFile(uri); file.Text(nil) != "new" {
		t.Errorf("expected the stored file to be refreshed, got %q", file.Text(nil))
	}

	f.remove(uri)
	changed, deleted, _ = f.watched(lsp.Deleted, uri)
	expectURIs(t, "changed", changed)
	expectURIs(t, "deleted", deleted)
	if f.store.GetFile(uri) != nil {
		t.Error("deleted file should have been removed from the store")
	}
	if f.store.GetOverlay(uri) == nil {
		t.Error("open document should be kept")
	}
}

func TestFileEvents_Capabilities(t *testing.T) {
	f := newFileEventFixture(t)
	server := f.sc.MustGet[lsp.Server]()

	params := &lsp.ParamInitialize{}
	result, err := server.Initialize(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	fileOperations := result.Capabilities.Workspace.FileOperations
	if fileOperations == nil || fileOperations.DidCreate == nil || fileOperations.DidRename == nil || fileOperations.DidDelete == nil {
		t.Fatalf("expected the file operation notifications to be advertised, got %+v", fileOperations)
	}
	if glob := fileOperations.DidDelete.Filters[0].Pattern.Glob; glob != "**/*" {
		t.Errorf("expected the glob of the watcher, got %q", glob)
	}
	handler := f.handler.(*DefaultFileEventHandler)
	if handler.watchFiles.Load() {
		t.Error("watchers must not be registered without dynamic registration support")
	}

	params.Capabilities.Workspace.DidChangeWatchedFiles.DynamicRegistration = true
	if _, err := server.Initialize(context.Background(), params); err != nil {
		t.Fatal(err)
	}
	if !handler.watchFiles.Load() {
		t.Error("watchers should be registered with dynamic registration support")
	}
	// The registration options are sent as they are.
	options, err := json.Marshal(lsp.DidChangeWatchedFilesRegistrationOptions{Watchers: f.handler.Watchers()})
	if err != nil || !strings.Contains(string(options), `"globPattern":"**/*"`) {
		t.Errorf("unexpected registration options %s (error: %v)", options, err)
	}
}
