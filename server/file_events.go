// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package server

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log"
	"path"
	"strings"
	"sync/atomic"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/textdoc"
	"typefox.dev/fastbelt/util/collections"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
	"typefox.dev/lsp"
)

// FileEventHandler is a service that keeps the workspace in sync with files
// that are created, changed, deleted, or renamed without being open in an
// editor. The client reports such changes through two channels:
//
//   - workspace/didCreateFiles, workspace/didDeleteFiles, and
//     workspace/didRenameFiles for operations the user performs in the client.
//   - workspace/didChangeWatchedFiles for every other change in the file
//     system, such as a version control checkout or a code generator.
//
// A client may report the same change through both channels.
type FileEventHandler interface {
	// Watchers returns the file system watchers for
	// workspace/didChangeWatchedFiles. The implementation registers them on
	// the client itself, see [InitializedParticipant]. A folder is only
	// reported if a pattern matches the folder itself.
	Watchers() []lsp.FileSystemWatcher
	DidChangeWatchedFiles(ctx context.Context, params *lsp.DidChangeWatchedFilesParams)
	DidCreateFiles(ctx context.Context, params *lsp.CreateFilesParams)
	DidDeleteFiles(ctx context.Context, params *lsp.DeleteFilesParams)
	DidRenameFiles(ctx context.Context, params *lsp.RenameFilesParams)
}

// DefaultFileEventHandler is the default implementation of [FileEventHandler].
//
// It watches every file of the workspace and treats each event as a hint
// that a URI may have changed: the actual state is read from the
// [workspace.FileSystem]. Create and change events that are reported twice,
// late, or in a different order than the changes happened therefore lead to
// the same result. A delete event is applied as reported, unless the same
// notification also reports the URI as created or changed: one that arrives
// late for a file that exists again removes its document until the next event
// for that file.
//
// Files and folders are loaded if the [workspace.IncludeFilter] includes them,
// as on startup by the [workspace.Initializer]. A deleted folder removes all
// documents below it. Documents that are open in an editor keep the content of
// the editor; only their [textdoc.File] in the [textdoc.Store] is refreshed.
//
// The changes are applied while holding the [workspace.Lock] for writing and
// are followed by a rebuild through [workspace.DocumentUpdater]. Events that
// do not concern the workspace do not acquire the lock, so they do not cancel
// a running build. Without a [workspace.FileSystem] or a
// [workspace.IncludeFilter], all events are ignored.
//
// The watchers are registered on the client once the server is initialized,
// if the client supports registering them dynamically; the protocol has no
// other way to announce them.
type DefaultFileEventHandler struct {
	sc *service.Container
	// watchFiles is set if the client supports registering watchers.
	watchFiles atomic.Bool
}

var _ InitializeParticipant = (*DefaultFileEventHandler)(nil)
var _ InitializedParticipant = (*DefaultFileEventHandler)(nil)

// NewDefaultFileEventHandler creates a new [DefaultFileEventHandler].
func NewDefaultFileEventHandler(sc *service.Container) FileEventHandler {
	return &DefaultFileEventHandler{sc: sc}
}

// OnServerInitialize implements [InitializeParticipant] by recording whether
// the client supports registering file watchers.
func (s *DefaultFileEventHandler) OnServerInitialize(params *lsp.ParamInitialize) {
	s.watchFiles.Store(params.Capabilities.Workspace.DidChangeWatchedFiles.DynamicRegistration)
}

// OnServerInitialized implements [InitializedParticipant] by registering the
// watchers on the client, without waiting for its response.
func (s *DefaultFileEventHandler) OnServerInitialized(*lsp.InitializedParams) {
	watchers := s.Watchers()
	if !s.watchFiles.Load() || len(watchers) == 0 {
		return
	}
	connection, err := s.sc.Get[*Connection]()
	if err != nil || connection.Value == nil || connection.closing() {
		return
	}
	// Run in goroutine, cannot wait on client response
	go func() {
		err := lsp.ClientDispatcher(connection.Value).RegisterCapability(context.Background(), &lsp.RegistrationParams{
			Registrations: []lsp.Registration{{
				ID:              "fastbelt/didChangeWatchedFiles",
				Method:          "workspace/didChangeWatchedFiles",
				RegisterOptions: lsp.DidChangeWatchedFilesRegistrationOptions{Watchers: watchers},
			}},
		})
		if err != nil {
			log.Printf("failed to register file watchers: %v", err)
		}
	}()
}

// Watchers returns a single watcher for all files and folders.
func (s *DefaultFileEventHandler) Watchers() []lsp.FileSystemWatcher {
	// Folders must match as well: deleting or moving a folder is reported for
	// the folder only, not for the files in it.
	return []lsp.FileSystemWatcher{{GlobPattern: lsp.GlobPatternFromPattern("**/*")}}
}

func (s *DefaultFileEventHandler) DidChangeWatchedFiles(ctx context.Context, params *lsp.DidChangeWatchedFilesParams) {
	events := make([]fileEvent, len(params.Changes))
	for i, change := range params.Changes {
		events[i] = fileEvent{core.ParseURI(string(change.URI)), change.Type}
	}
	s.sync(ctx, events)
}

func (s *DefaultFileEventHandler) DidCreateFiles(ctx context.Context, params *lsp.CreateFilesParams) {
	events := make([]fileEvent, len(params.Files))
	for i, file := range params.Files {
		events[i] = fileEvent{core.ParseURI(file.URI), lsp.Created}
	}
	s.sync(ctx, events)
}

func (s *DefaultFileEventHandler) DidDeleteFiles(ctx context.Context, params *lsp.DeleteFilesParams) {
	events := make([]fileEvent, len(params.Files))
	for i, file := range params.Files {
		events[i] = fileEvent{core.ParseURI(file.URI), lsp.Deleted}
	}
	s.sync(ctx, events)
}

func (s *DefaultFileEventHandler) DidRenameFiles(ctx context.Context, params *lsp.RenameFilesParams) {
	events := make([]fileEvent, 0, 2*len(params.Files))
	for _, file := range params.Files {
		events = append(events,
			fileEvent{core.ParseURI(file.OldURI), lsp.Deleted},
			fileEvent{core.ParseURI(file.NewURI), lsp.Created},
		)
	}
	s.sync(ctx, events)
}

// fileEvent is a file or folder that was created, changed, or deleted.
type fileEvent struct {
	uri  core.URI
	kind lsp.FileChangeType
}

// fileOperationOptions returns the file operation notifications to advertise
// for watchers, or nil if no watcher has a plain glob pattern.
func fileOperationOptions(watchers []lsp.FileSystemWatcher) *lsp.FileOperationOptions {
	var filters []lsp.FileOperationFilter
	for _, watcher := range watchers {
		if pattern := watcher.GlobPattern.Pattern; pattern != nil {
			filters = append(filters, lsp.FileOperationFilter{Pattern: lsp.FileOperationPattern{Glob: *pattern}})
		}
	}
	if len(filters) == 0 {
		return nil
	}
	registration := &lsp.FileOperationRegistrationOptions{Filters: filters}
	return &lsp.FileOperationOptions{DidCreate: registration, DidRename: registration, DidDelete: registration}
}

// sync brings the workspace up to date with the file system for events.
func (s *DefaultFileEventHandler) sync(ctx context.Context, events []fileEvent) {
	fileSystem, err := s.sc.Get[workspace.FileSystem]()
	if err != nil {
		return
	}
	filter, err := s.sc.Get[workspace.IncludeFilter]()
	if err != nil {
		return
	}
	run := &fileSync{
		sc:         s.sc,
		fileSystem: fileSystem,
		filter:     filter,
		store:      s.sc.MustGet[textdoc.Store](),
		documents:  s.sc.MustGet[workspace.DocumentManager](),
		changed:    map[lsp.DocumentURI]textdoc.Handle{},
		deleted:    map[lsp.DocumentURI]core.URI{},
	}
	// A write cancels the running build. Watching all files reports many
	// events that do not concern the workspace, which must not do that.
	if s.workspaceLoaded() && !run.relevant(ctx, events) {
		return
	}
	// Like the document synchronizer, do not bind the write to the context of
	// the notification.
	workspace.UpdateInLock(context.Background(), s.sc, func(writeCtx context.Context) ([]textdoc.Handle, []core.URI, func()) {
		// The write's context is cancelled as soon as a newer write arrives,
		// which must not skip loading the files.
		run.apply(context.WithoutCancel(writeCtx), events)
		changed := make([]textdoc.Handle, 0, len(run.changed))
		for _, handle := range run.changed {
			changed = append(changed, handle)
		}
		deleted := make([]core.URI, 0, len(run.deleted))
		for _, uri := range run.deleted {
			deleted = append(deleted, uri)
		}
		return changed, deleted, nil
	})
}

// workspaceLoaded reports whether the [workspace.Initializer] has loaded the
// workspace files. Until then, the [workspace.DocumentManager] cannot tell
// whether an event concerns the workspace.
func (s *DefaultFileEventHandler) workspaceLoaded() bool {
	initializer, err := s.sc.Get[workspace.Initializer]()
	if err != nil {
		return true
	}
	select {
	case <-initializer.Ready():
		return true
	default:
		return false
	}
}

// fileSync applies one batch of file events to the workspace.
type fileSync struct {
	sc         *service.Container
	fileSystem workspace.FileSystem
	filter     workspace.IncludeFilter
	store      textdoc.Store
	documents  workspace.DocumentManager
	// changed and deleted are the result of apply, keyed by URI so that the
	// last state of a URI wins.
	changed map[lsp.DocumentURI]textdoc.Handle
	deleted map[lsp.DocumentURI]core.URI
}

// relevant reports whether any of the events may change the workspace. It
// does not modify anything and is called without the workspace lock.
func (r *fileSync) relevant(ctx context.Context, events []fileEvent) bool {
	if len(r.deletedDocuments(events)) > 0 {
		return true
	}
	for _, event := range events {
		if event.kind == lsp.Deleted {
			continue
		}
		if included, _ := r.includedFile(event.uri); included || r.includedDir(ctx, event) {
			return true
		}
	}
	return false
}

// apply updates the [textdoc.Store] for events and records the changed and
// deleted documents. It must be called while holding the workspace lock for
// writing.
func (r *fileSync) apply(ctx context.Context, events []fileEvent) {
	// Deletions first, in whatever order the events arrived: a URI that exists
	// (again) is loaded from the file system below.
	for _, uri := range r.deletedDocuments(events) {
		r.remove(uri)
	}
	for _, event := range events {
		if event.kind == lsp.Deleted {
			continue
		}
		// Folders first: a folder may have a name that matches a language.
		if r.includedDir(ctx, event) {
			// A folder that was created with content, or moved into the
			// workspace: the client does not report the files in it.
			err := workspace.WalkIncluded(ctx, r.fileSystem, r.filter, event.uri, func(uri core.URI, languageID string) {
				r.load(ctx, uri, languageID)
			})
			if err != nil {
				log.Printf("failed to load created folder %s: %v", event.uri.StringUnencoded(), err)
			}
		} else if included, languageID := r.includedFile(event.uri); included {
			r.load(ctx, event.uri, languageID)
		}
	}
}

// load reads the file at uri into the [textdoc.Store] and records it as
// changed if its content differs from the stored one.
func (r *fileSync) load(ctx context.Context, uri core.URI, languageID string) {
	content, err := r.fileSystem.ReadFile(ctx, uri)
	if errors.Is(err, fs.ErrNotExist) {
		// Deleted in the meantime; the event for that may not have arrived yet.
		r.remove(uri)
		return
	}
	if err != nil {
		// The state of the file is unknown, keep the document as it is.
		log.Printf("failed to read file %s: %v", uri.StringUnencoded(), err)
		return
	}
	documentURI := uri.DocumentURI()
	if existing := r.store.GetFile(documentURI); existing != nil && bytes.Equal(existing.Content(), content) {
		// For example a file that was saved from the editor and then closed.
		return
	}
	file := textdoc.NewFile(documentURI, languageID, 0, string(content))
	r.store.AddFile(file)
	if r.store.GetOverlay(documentURI) != nil {
		// The editor content takes precedence until the document is closed.
		return
	}
	r.changed[documentURI] = file
	delete(r.deleted, documentURI)
}

// remove removes the file at uri from the [textdoc.Store] and records it as
// deleted.
func (r *fileSync) remove(uri core.URI) {
	documentURI := uri.DocumentURI()
	r.store.RemoveFile(documentURI)
	delete(r.changed, documentURI)
	if r.store.GetOverlay(documentURI) != nil {
		// Still open in an editor, which is now the only source of the
		// document. Closing it removes the document.
		return
	}
	if r.documents.Has(uri) {
		r.deleted[documentURI] = uri
	}
}

// deletedDocuments returns the URIs of the managed documents and stored files
// that are located at or below a URI of a delete event. A URI may be returned
// twice.
func (r *fileSync) deletedDocuments(events []fileEvent) []core.URI {
	deleted := collections.Set[string]{}
	for _, event := range events {
		if event.kind == lsp.Deleted {
			deleted.Add(locationKey(event.uri, event.uri.Path()))
		}
	}
	if len(deleted) == 0 {
		return nil
	}
	var result []core.URI
	check := func(uri core.URI) {
		// Check the document and each of its parent folders.
		for p := uri.Path(); ; p = path.Dir(p) {
			if deleted.Has(locationKey(uri, p)) {
				result = append(result, uri)
				break
			}
			if p == "/" || p == "." {
				break
			}
		}
	}
	for doc := range r.documents.All() {
		check(doc.URI)
	}
	// A file loaded by the previous write is only managed once that write's
	// update ran, which the lock-free call from relevant may precede.
	for _, uri := range r.store.KeysFiles() {
		check(core.ParseURI(string(uri)))
	}
	return result
}

// locationKey identifies the file or folder at path p in the file system of uri.
func locationKey(uri core.URI, p string) string {
	if len(p) > 1 {
		// Clients may report a folder with a trailing slash.
		p = strings.TrimSuffix(p, "/")
	}
	empty := ""
	return uri.With(nil, nil, &p, &empty, &empty).StringUnencoded()
}

// includedFile reports whether uri, taken as a file, belongs to the
// workspace, and returns its language ID.
func (r *fileSync) includedFile(uri core.URI) (bool, string) {
	included, languageID := r.filter.Include(workspace.DirEntry{IsFile: true, URI: uri})
	return included && r.parentsIncluded(uri), languageID
}

// includedDir reports whether event created a folder that belongs to the
// workspace.
func (r *fileSync) includedDir(ctx context.Context, event fileEvent) bool {
	if event.kind != lsp.Created {
		return false
	}
	// Ask the filter first: with a client file system, Stat is a request.
	included, _ := r.filter.Include(workspace.DirEntry{IsDir: true, URI: event.uri})
	if !included || !r.parentsIncluded(event.uri) {
		return false
	}
	entry, err := r.fileSystem.Stat(ctx, event.uri)
	return err == nil && entry.IsDir
}

// parentsIncluded reports whether the filter includes all folders between
// uri and a workspace folder that contains it. The initial load of the
// workspace does not descend into excluded folders, such as hidden ones, and
// events for their content must not load it either.
func (r *fileSync) parentsIncluded(uri core.URI) bool {
	folders, err := r.sc.Get[*WorkspaceFolders]()
	if err != nil {
		return true
	}
	contained := false
	for _, folder := range folders.Value {
		root := core.ParseURI(folder.URI)
		if root.Scheme() != uri.Scheme() || root.Authority() != uri.Authority() {
			continue
		}
		rootPath := strings.TrimSuffix(root.Path(), "/")
		if !strings.HasPrefix(uri.Path(), rootPath+"/") {
			continue
		}
		contained = true
		included := true
		for p := path.Dir(uri.Path()); included && len(p) > len(rootPath) && p != "/"; p = path.Dir(p) {
			included, _ = r.filter.Include(workspace.DirEntry{IsDir: true, URI: uri.WithPath(p)})
		}
		if included {
			// Workspace folders may be nested: one that loads uri is enough.
			return true
		}
	}
	return !contained
}
