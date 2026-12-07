// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package workspace

import (
	"context"
	"log"
	"runtime/debug"
	"slices"
	"sync"

	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/textdoc"
	"typefox.dev/fastbelt/util/collections"
	"typefox.dev/fastbelt/util/service"
)

// DocumentUpdater applies text-document changes to the workspace and triggers
// rebuilds. It sits between the LSP document sync layer and [Builder].
//
// The updater does not acquire the [Lock] itself: callers serialize updates
// by calling it from within a [Lock.Write] task, which also cancels
// in-progress builds when new changes arrive.
type DocumentUpdater interface {
	// Update creates or updates [core.Document] values for changed handles,
	// removes deleted URIs from [DocumentManager], and rebuilds the workspace.
	// It runs synchronously and returns once the build has finished or ctx
	// was cancelled.
	//
	// Update must be called under [Lock.Write], with the context passed to
	// the write task as ctx. The document mutations are always applied; only
	// the build is cut short when ctx is cancelled by a newer write, and that
	// write is then responsible for building the documents left incomplete.
	Update(ctx context.Context, changed []textdoc.Handle, deleted []core.URI)
	// OnUpdate registers a [DocumentUpdateListener] that is called for every
	// update that changes or deletes a document.
	// The returned function removes the listener again; calling the returned
	// function more than once has no effect. An update that is already notifying
	// its listeners may still call a listener that was removed in the meantime.
	OnUpdate(listener DocumentUpdateListener) (dispose func())
}

// DocumentUpdateListener is called by [DocumentUpdater.Update] with the URIs
// of the changed and deleted documents. Updates that neither change nor
// delete a document, and only finish a pending build, are not reported.
// Listeners are invoked synchronously in the order they were registered.
//
// Listeners run after the changes were applied to the [DocumentManager] and
// before the workspace is rebuilt, while the [Lock] is held for writing.
type DocumentUpdateListener func(ctx context.Context, changed []core.URI, deleted []core.URI)

// DefaultDocumentUpdater is the default implementation of [DocumentUpdater].
type DefaultDocumentUpdater struct {
	sc        *service.Container
	mu        sync.RWMutex
	listeners []*DocumentUpdateListener
}

// OnUpdate registers a [DocumentUpdateListener] that is called for every update
// that changes or deletes a document. The returned function removes the
// listener again.
func (s *DefaultDocumentUpdater) OnUpdate(listener DocumentUpdateListener) func() {
	// Functions are not comparable: the pointer identifies this registration,
	// also if the same listener is registered more than once.
	entry := &listener
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, entry)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if i := slices.Index(s.listeners, entry); i >= 0 {
			// Build a new slice rather than shifting in place, which keeps
			// the order and leaves snapshots taken by notify untouched.
			s.listeners = slices.Concat(s.listeners[:i], s.listeners[i+1:])
		}
	}
}

// notify reports the changed and deleted documents to the update listeners.
func (s *DefaultDocumentUpdater) notify(ctx context.Context, changed []core.URI, deleted []core.URI) {
	if len(changed) == 0 && len(deleted) == 0 {
		return
	}
	s.mu.RLock()
	listeners := slices.Clone(s.listeners)
	s.mu.RUnlock()
	for _, listener := range listeners {
		(*listener)(ctx, changed, deleted)
	}
}

// NewDefaultDocumentUpdater returns a [DocumentUpdater] that coordinates
// [DocumentManager], [DocumentChangeImpact], and [Builder].
func NewDefaultDocumentUpdater(sc *service.Container) DocumentUpdater {
	return &DefaultDocumentUpdater{sc: sc}
}

func (s *DefaultDocumentUpdater) Update(ctx context.Context, changed []textdoc.Handle, deleted []core.URI) {
	docManager := s.sc.MustGet[DocumentManager]()
	changeImpact := s.sc.MustGet[DocumentChangeImpact]()
	builder := s.sc.MustGet[Builder]()
	// The caller holds the write lock, so this is the mutation phase: documents
	// may be replaced, deleted, and reset until the build starts below.
	changedURIs := make(collections.Set[string], len(changed)+len(deleted))
	changedList := make([]core.URI, 0, len(changed))
	for _, handle := range changed {
		doc := core.NewDocument(handle)
		docManager.Set(doc)
		changedURIs.Add(doc.URI.StringUnencoded())
		changedList = append(changedList, doc.URI)
	}
	for _, uri := range deleted {
		docManager.Delete(uri)
		changedURIs.Add(uri.StringUnencoded())
	}
	s.notify(ctx, changedList, deleted)

	// Reset documents that depend on a changed document so their references
	// are resolved again, then collect every document that has not yet
	// completed all build phases. This covers the changed documents, the
	// documents reset above, documents left incomplete by a previously
	// cancelled build, and documents that have not been built at all
	// (e.g. after the initial workspace load). Relinked documents keep
	// their parsed AST, exported symbols, and local symbols because the
	// documents themselves did not change.
	keepState := core.DocStateLexed |
		core.DocStateParsed |
		core.DocStateExportedSymbols |
		core.DocStateLocalSymbols
	docs := make([]*core.Document, 0, len(changed)+10)
	for doc := range docManager.All() {
		if !changedURIs.Has(doc.URI.StringUnencoded()) && changeImpact.Affected(doc, changedURIs) {
			builder.Reset(doc, keepState)
		}
		if !doc.State().IsComplete() {
			docs = append(docs, doc)
		}
	}

	if err := builder.Build(ctx, docs); err != nil {
		if ctx.Err() == nil {
			log.Printf("build failed: %v", err)
		}
	}
}

// UpdateInLock is a utility function to call the [DocumentUpdater.Update] method within the
// [Lock.Write] context. Both services are retrieved from the supplied service container.
// The function calls apply within a locked write context and returns as soon as the update starts.
// This will run the workspace update concurrently without blocking the language server for any
// incoming notifications or updates.
// If a notify function is returned from apply, it will be called right after the function returns.
//
// The update will be cancelled if the specified context is cancelled.
func UpdateInLock(ctx context.Context, sc *service.Container, apply func(ctx context.Context) (changed []textdoc.Handle, deleted []core.URI, notify func())) {
	lock := sc.MustGet[Lock]()
	applied := make(chan struct{})
	go lock.Write(ctx, func(writeCtx context.Context) {
		defer RecoverWrite("workspace update")
		changed, deleted, notify := func() ([]textdoc.Handle, []core.URI, func()) {
			defer close(applied)
			return apply(writeCtx)
		}()
		if notify != nil {
			notify()
		}
		updater := sc.MustGet[DocumentUpdater]()
		updater.Update(writeCtx, changed, deleted)
	})
	<-applied
}

// DocumentChangeImpact reports whether a document should be relinked in response
// to changes in other documents.
type DocumentChangeImpact interface {
	// Affected reports whether doc is affected by changedURIs and thus should be
	// relinked.
	Affected(doc *core.Document, changedURIs collections.Set[string]) bool
}

// DefaultDocumentChangeImpact is the default implementation of [DocumentChangeImpact].
type DefaultDocumentChangeImpact struct {
	sc *service.Container
}

// NewDefaultDocumentChangeImpact returns a [DocumentChangeImpact] that inspects
// [core.Document.References].
func NewDefaultDocumentChangeImpact(sc *service.Container) DocumentChangeImpact {
	return &DefaultDocumentChangeImpact{sc: sc}
}

// Affected reports whether doc contains a cross-document reference to any of the
// documents identified by changedURIs. URIs are compared using
// [core.URI.StringUnencoded].
//
// References to nodes within doc itself are ignored: such local references cannot
// be invalidated by a change to another document.
//
// Documents with unresolved references are also considered affected, since they
// might resolve against a symbol introduced by the change.
func (s *DefaultDocumentChangeImpact) Affected(doc *core.Document, changedURIs collections.Set[string]) bool {
	docURI := doc.URI.StringUnencoded()
	for _, ref := range doc.References {
		targetDescription := ref.Description()
		if targetDescription == nil || ref.Error() != nil {
			// Failed to resolve, or an error, so relink document
			return true
		}
		targetURI := targetDescription.URI
		if targetURI == nil {
			continue
		}
		target := targetURI.StringUnencoded()
		if target == docURI {
			continue
		}
		if changedURIs.Has(target) {
			return true
		}
	}
	return false
}

// RecoverWrite recovers a panic of a write task (what describes the task) and
// logs it with its stack trace; defer it at the start of the task. A panic of
// a write task runs on its own goroutine and would end the process. Recovered,
// the task ends and releases the lock; the documents it did not build stay
// incomplete, and the next write builds them.
func RecoverWrite(what string) {
	if r := recover(); r != nil {
		log.Printf("panic in %s: %v\n%s", what, r, debug.Stack())
	}
}
