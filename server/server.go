// Copyright 2025 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"runtime/debug"
	"slices"

	"golang.org/x/exp/jsonrpc2"
	core "typefox.dev/fastbelt"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
	"typefox.dev/lsp"
)

// InitializeParticipant is an interface for services that want to
// participate in the LSP server initialization process.
//
// All services implementing this interface and registered in the [service.Container]
// instance will have their [InitializeParticipant.OnServerInitialize]
// method called during the [lsp.Server.Initialize] request.
type InitializeParticipant interface {
	OnServerInitialize(params *lsp.ParamInitialize)
}

// InitializedParticipant is an interface for services that want to act once
// the client has received the initialize response, which is the earliest
// point at which the server may send requests such as
// client/registerCapability.
//
// All services implementing this interface and registered in the [service.Container]
// instance will have their [InitializedParticipant.OnServerInitialized]
// method called during the [lsp.Server.Initialized] notification, before the
// workspace is loaded. The notification waits for the method to return, so a
// participant must not wait for a response of the client in it.
type InitializedParticipant interface {
	OnServerInitialized(params *lsp.InitializedParams)
}

// DocumentStateRequirements is an interface for services that require a certain document state
// to be reached before they can be used. If a service does not implement this interface,
// the language server will assume that the service can only run after the workspace has been
// fully built.
//
// A per-document requirement only covers the requested document. Other
// documents may still be building: a service may resolve references into
// them, but must not rely on their later build results, such as
// [core.Document.ReferenceDescriptions] or diagnostics.
type DocumentStateRequirements interface {
	// RequiredState returns the document state that must be reached before
	// the service can be used. The boolean value indicates whether the full
	// workspace needs to be in this state (true) or only the document being
	// processed (false).
	RequiredState() (core.DocumentState, bool)
}

// optionsIf returns a fresh *O if a service of type S is registered, nil otherwise.
// Used to advertise a server capability only when a provider service exists.
func optionsIf[S, O any](sc *service.Container) *O {
	if sc.Has[S]() {
		return new(O)
	}
	return nil
}

// DefaultLanguageServer is the default implementation of the [lsp.Server]
// interface. It contains no feature logic: it delegates each supported LSP
// method to the registered service. Besides that, it builds the initialize
// response and, on the initialized notification, runs the
// [workspace.Initializer] and the initial build while holding the
// [workspace.Lock] for writing. The notification returns once the lock is
// held; loading the workspace files and the initial build continue in the
// background. The first document change that follows waits for the files to
// be loaded, cancels the initial build, and rebuilds the workspace itself.
//
// A feature capability is advertised only if its provider service is
// registered, with two exceptions: text document sync is always advertised,
// and signature help additionally requires [SignatureHelpTriggers] with at
// least one trigger character.
//
// Feature requests wait for [workspace.Initializer.Ready] and then run while
// holding the [workspace.Lock] for reading. workspace/executeCommand does
// neither, so a [CommandProvider] that reads the workspace must do both
// itself.
type DefaultLanguageServer struct {
	sc *service.Container
}

// NewDefaultLanguageServer creates a new [DefaultLanguageServer].
func NewDefaultLanguageServer(sc *service.Container) lsp.Server {
	return &DefaultLanguageServer{sc: sc}
}

func (s *DefaultLanguageServer) Initialize(ctx context.Context, params *lsp.ParamInitialize) (*lsp.InitializeResult, error) {
	// From now on, log messages may be sent to the client: the LSP
	// specification allows them while the initialize request is pending.
	if connection, err := s.sc.Get[*Connection](); err == nil {
		connection.SetInitialized()
	}
	// Initialize all participants first
	for service := range s.sc.GetAll[InitializeParticipant]() {
		service.OnServerInitialize(params)
	}
	workspaceFolders, err := s.sc.Get[*WorkspaceFolders]()
	if err != nil {
		return nil, err
	}
	workspaceFolders.Value = params.WorkspaceFolders
	var workspaceOptions *lsp.WorkspaceOptions
	if contentProvider, err := s.sc.Get[TextDocumentContentProvider](); err == nil {
		content := lsp.WorkspaceOptionsTextDocumentContentFromTextDocumentContentOptions(lsp.TextDocumentContentOptions{
			Schemes: contentProvider.Schemes(),
		})
		workspaceOptions = &lsp.WorkspaceOptions{TextDocumentContent: &content}
	}
	if fileEvents, err := s.sc.Get[FileEventHandler](); err == nil {
		if fileOperations := fileOperationOptions(fileEvents.Watchers()); fileOperations != nil {
			if workspaceOptions == nil {
				workspaceOptions = &lsp.WorkspaceOptions{}
			}
			workspaceOptions.FileOperations = fileOperations
		}
	}
	completionOptions := optionsIf[CompletionProvider, lsp.CompletionOptions](s.sc)
	if completionOptions != nil {
		if triggers, err := s.sc.Get[CompletionTriggers](); err == nil && triggers != nil {
			completionOptions.TriggerCharacters = triggers.TriggerCharacters()
		}
	}
	var semanticTokensRegistrationOptions *lsp.SemanticTokensRegistrationOptions
	if tokenProvider, err := s.sc.Get[SemanticTokensProvider](); err == nil && tokenProvider != nil {
		full := lsp.SemanticTokensOptionsFullFromBool(true)
		semanticTokensRegistrationOptions = &lsp.SemanticTokensRegistrationOptions{
			SemanticTokensOptions: lsp.SemanticTokensOptions{
				Legend: tokenProvider.Legend(),
				Full:   &full,
			},
		}
	}
	var renameProvider *lsp.RenameOptions
	if s.sc.Has[RenameProvider]() {
		renameProvider = &lsp.RenameOptions{PrepareProvider: true}
	}
	positionEncoding := lsp.UTF16
	return &lsp.InitializeResult{
		Capabilities: lsp.ServerCapabilities{
			PositionEncoding: &positionEncoding,
			Workspace:        workspaceOptions,
			TextDocumentSync: &lsp.TextDocumentSyncOptions{
				OpenClose:         true,
				WillSave:          true,
				WillSaveWaitUntil: true,
				Save:              &lsp.SaveOptions{IncludeText: true},
				Change:            lsp.Incremental,
			},
			CompletionProvider:        completionOptions,
			DefinitionProvider:        optionsIf[DefinitionProvider, lsp.DefinitionOptions](s.sc),
			DocumentSymbolProvider:    optionsIf[DocumentSymbolProvider, lsp.DocumentSymbolOptions](s.sc),
			FoldingRangeProvider:      optionsIf[FoldingRangeProvider, lsp.FoldingRangeRegistrationOptions](s.sc),
			DocumentHighlightProvider: optionsIf[DocumentHighlightProvider, lsp.DocumentHighlightOptions](s.sc),
			WorkspaceSymbolProvider:   optionsIf[WorkspaceSymbolProvider, lsp.WorkspaceSymbolOptions](s.sc),
			HoverProvider:             optionsIf[HoverProvider, lsp.HoverOptions](s.sc),
			ReferencesProvider:        optionsIf[ReferencesProvider, lsp.ReferenceOptions](s.sc),
			RenameProvider:            renameProvider,
			SemanticTokensProvider:    semanticTokensRegistrationOptions,
			DeclarationProvider:       optionsIf[DeclarationProvider, lsp.DeclarationRegistrationOptions](s.sc),
			ImplementationProvider:    optionsIf[ImplementationProvider, lsp.ImplementationRegistrationOptions](s.sc),
			TypeDefinitionProvider:    optionsIf[TypeDefinitionProvider, lsp.TypeDefinitionRegistrationOptions](s.sc),
			CallHierarchyProvider:     optionsIf[CallHierarchyProvider, lsp.CallHierarchyRegistrationOptions](s.sc),
			TypeHierarchyProvider:     optionsIf[TypeHierarchyProvider, lsp.TypeHierarchyRegistrationOptions](s.sc),
			InlayHintProvider: func() *lsp.InlayHintRegistrationOptions {
				provider, err := s.sc.Get[InlayHintProvider]()
				if err != nil {
					return nil
				}
				_, resolving := provider.(ResolvingInlayHintProvider)
				return &lsp.InlayHintRegistrationOptions{InlayHintOptions: lsp.InlayHintOptions{ResolveProvider: resolving}}
			}(),
			SignatureHelpProvider: buildSignatureHelpOptions(s.sc),
			CodeActionProvider: func() *lsp.CodeActionOptions {
				provider, err := s.sc.Get[CodeActionProvider]()
				if err != nil {
					return nil
				}
				_, resolving := provider.(ResolvingCodeActionProvider)
				return &lsp.CodeActionOptions{ResolveProvider: resolving}
			}(),
			CodeLensProvider: func() *lsp.CodeLensOptions {
				provider, err := s.sc.Get[CodeLensProvider]()
				if err != nil {
					return nil
				}
				_, resolving := provider.(ResolvingCodeLensProvider)
				return &lsp.CodeLensOptions{ResolveProvider: resolving}
			}(),
			DocumentLinkProvider: func() *lsp.DocumentLinkOptions {
				provider, err := s.sc.Get[DocumentLinkProvider]()
				if err != nil {
					return nil
				}
				_, resolving := provider.(ResolvingDocumentLinkProvider)
				return &lsp.DocumentLinkOptions{ResolveProvider: resolving}
			}(),
			ExecuteCommandProvider: func() *lsp.ExecuteCommandOptions {
				provider, err := s.sc.Get[CommandProvider]()
				if err != nil {
					return nil
				}
				return &lsp.ExecuteCommandOptions{Commands: provider.Commands()}
			}(),
		},
	}, nil
}

func buildSignatureHelpOptions(sc *service.Container) *lsp.SignatureHelpOptions {
	if !sc.Has[SignatureHelpProvider]() {
		return nil
	}
	triggers, err := sc.Get[SignatureHelpTriggers]()
	if err != nil {
		return nil
	}
	triggerChars := triggers.TriggerCharacters()
	if len(triggerChars) == 0 {
		return nil
	}
	return &lsp.SignatureHelpOptions{
		TriggerCharacters:   triggerChars,
		RetriggerCharacters: triggers.RetriggerCharacters(),
	}
}

func (s *DefaultLanguageServer) Initialized(ctx context.Context, params *lsp.InitializedParams) error {
	for service := range s.sc.GetAll[InitializedParticipant]() {
		service.OnServerInitialized(params)
	}
	if initializer, err := s.sc.Get[workspace.Initializer](); err == nil {
		lock, err := s.sc.Get[workspace.Lock]()
		if err != nil {
			return err
		}
		workspaceFolders := s.sc.MustGet[*WorkspaceFolders]().Value
		// Run the initializer and the initial build under the write lock in a goroutine.
		// The notification only waits until the write lock is held, so that later
		// notifications (like textDocument/didOpen) queue their writes behind this one.
		// Loading the workspace files can take a while (large workspace, slow disk, etc.),
		// so it does not wait for that, nor for the initial build, which those writes can cancel.
		acquired := make(chan struct{})
		// Use a new context, otherwise the initialization gets cancelled when this function returns
		initializeCtx := context.Background()
		go lock.Write(initializeCtx, func(writeCtx context.Context) {
			defer workspace.RecoverWrite("workspace initialization")
			close(acquired)
			log.Print("Initializer running...")
			// Never cancel the workspace initialization, otherwise we might skip loading
			// files from the workspace into documents.
			if err := initializer.Initialize(initializeCtx, workspaceFolders); err != nil {
				// Failed, continue with workspace build anyway
				log.Printf("Initializer failed: %v", err)
			} else {
				log.Println("Initializer done.")
			}
			// Initial documents are available, now build the workspace
			builder, err := s.sc.Get[workspace.Builder]()
			if err != nil {
				log.Println("No builder registered")
				return
			}
			documents, err := s.sc.Get[workspace.DocumentManager]()
			if err != nil {
				log.Println("No document manager registered")
				return
			}
			docs := slices.Collect(documents.All())
			err = builder.Build(writeCtx, docs)
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("Build failed with non-cancel err: %v", err)
			}
		})
		<-acquired
	}
	return nil
}

// Shutdown cancels the workspace build that is running, if any, without
// waiting for it to stop. The server keeps running until the exit
// notification; [lsp.ServerHandler] rejects the requests and drops the
// notifications that arrive in between, and [LifecycleHandler] records the
// shutdown, which stops the diagnostics and log messages sent to the client.
func (s *DefaultLanguageServer) Shutdown(ctx context.Context) error {
	if lock, err := s.sc.Get[workspace.Lock](); err == nil {
		// A new write cancels the one in progress. It then waits for that one
		// to return, which may take a while (loading the workspace files is
		// never cancelled), so the response does not wait for it.
		go lock.Write(context.Background(), func(context.Context) {})
	}
	return nil
}

// Exit does nothing: [LifecycleHandler] records the exit notification, which
// makes [StartLanguageServer] return.
func (s *DefaultLanguageServer) Exit(ctx context.Context) error {
	return nil
}

func (s *DefaultLanguageServer) DidOpen(ctx context.Context, params *lsp.DidOpenTextDocumentParams) error {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		documentSynchronizer.DidOpen(ctx, params)
	}
	return nil
}

func (s *DefaultLanguageServer) DidChange(ctx context.Context, params *lsp.DidChangeTextDocumentParams) error {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		documentSynchronizer.DidChange(ctx, params)
	}
	return nil
}

func (s *DefaultLanguageServer) DidClose(ctx context.Context, params *lsp.DidCloseTextDocumentParams) error {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		documentSynchronizer.DidClose(ctx, params)
	}
	return nil
}

func (s *DefaultLanguageServer) WillSave(ctx context.Context, params *lsp.WillSaveTextDocumentParams) error {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		documentSynchronizer.WillSave(ctx, params)
	}
	return nil
}

func (s *DefaultLanguageServer) WillSaveWaitUntil(ctx context.Context, params *lsp.WillSaveTextDocumentParams) ([]lsp.TextEdit, error) {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		return documentSynchronizer.WillSaveWaitUntil(ctx, params)
	}
	return nil, nil
}

func (s *DefaultLanguageServer) DidSave(ctx context.Context, params *lsp.DidSaveTextDocumentParams) error {
	if documentSynchronizer, err := s.sc.Get[DocumentSynchronizer](); err == nil {
		documentSynchronizer.DidSave(ctx, params)
	}
	return nil
}

// read runs do under a shared lock. It first waits until the
// [workspace.Initializer] (if registered) has loaded all workspace files.
// This only matters for requests handled before the initialized notification:
// from then on, the write lock is held for the initial load and build, so the
// lock alone makes readers wait. If provider implements
// [DocumentStateRequirements], the lock is scoped via [workspace.Lock.ReadAt]
// to the required state, and to the single document uri (if given and the
// provider doesn't need the full workspace). Otherwise it waits for the full
// workspace build via [workspace.Lock.Read].
func read(ctx context.Context, sc *service.Container, uri lsp.DocumentURI, provider any, do func(ctx context.Context)) error {
	if initializer, err := sc.Get[workspace.Initializer](); err == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		// Wait until the initializer is ready before continuing
		case <-initializer.Ready():
		}
	}
	lock, err := sc.Get[workspace.Lock]()
	if err != nil {
		return err
	}
	req, ok := provider.(DocumentStateRequirements)
	if !ok {
		return lock.Read(ctx, do)
	}
	var uris []core.URI
	state, entireWorkspace := req.RequiredState()
	if !entireWorkspace && uri != "" {
		uris = append(uris, core.ParseURI(string(uri)))
	}
	return lock.ReadAt(ctx, state, uris, do)
}

// dispatchRead resolves a provider service of type P and, inside a read lock
// (see read), invokes handle with it to produce the response. uri is the
// document the request targets, or "" for workspace-wide requests. If no
// provider of type P is registered, required determines whether that's
// reported as an error or treated as an empty result.
func dispatchRead[P, R any](sc *service.Container, ctx context.Context, uri lsp.DocumentURI, required bool, handle func(context.Context, P) (R, error)) (R, error) {
	var zero R
	provider, err := sc.Get[P]()
	if err != nil {
		if required {
			return zero, err
		}
		return zero, nil
	}
	var result R
	var providerErr error
	if err := read(ctx, sc, uri, provider, func(ctx context.Context) {
		result, providerErr = handle(ctx, provider)
	}); err != nil {
		return zero, err
	}
	return result, providerErr
}

func (s *DefaultLanguageServer) Completion(ctx context.Context, params *lsp.CompletionParams) (*lsp.CompletionList, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p CompletionProvider) (*lsp.CompletionList, error) {
		return p.HandleCompletionRequest(ctx, params)
	})
}

func (s *DefaultLanguageServer) Definition(ctx context.Context, params *lsp.DefinitionParams) ([]lsp.DefinitionLink, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p DefinitionProvider) ([]lsp.DefinitionLink, error) {
		return p.HandleDefinitionRequest(ctx, params)
	})
}

func (s *DefaultLanguageServer) References(ctx context.Context, params *lsp.ReferenceParams) ([]lsp.Location, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p ReferencesProvider) ([]lsp.Location, error) {
		return p.HandleReferencesRequest(ctx, params)
	})
}

// Implement other required Server interface methods with no-op implementations

func (s *DefaultLanguageServer) Progress(ctx context.Context, params *lsp.ProgressParams) error {
	return nil
}
func (s *DefaultLanguageServer) SetTrace(ctx context.Context, params *lsp.SetTraceParams) error {
	return nil
}
func (s *DefaultLanguageServer) IncomingCalls(ctx context.Context, params *lsp.CallHierarchyIncomingCallsParams) ([]lsp.CallHierarchyIncomingCall, error) {
	return dispatchRead(s.sc, ctx, params.Item.URI, false, func(ctx context.Context, p CallHierarchyProvider) ([]lsp.CallHierarchyIncomingCall, error) {
		return p.HandleIncomingCallsRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) OutgoingCalls(ctx context.Context, params *lsp.CallHierarchyOutgoingCallsParams) ([]lsp.CallHierarchyOutgoingCall, error) {
	return dispatchRead(s.sc, ctx, params.Item.URI, false, func(ctx context.Context, p CallHierarchyProvider) ([]lsp.CallHierarchyOutgoingCall, error) {
		return p.HandleOutgoingCallsRequest(ctx, params)
	})
}

// dispatchResolveRead resolves a provider service of type P and, if it also
// implements the resolving sub-interface RP, invokes handle with it inside a
// workspace read lock to produce the resolved value. If no provider of type P
// is registered, or the registered one doesn't implement RP, params is
// returned unchanged.
func dispatchResolveRead[P, RP, T any](sc *service.Container, ctx context.Context, params T, handle func(context.Context, RP, T) (T, error)) (T, error) {
	provider, err := sc.Get[P]()
	if err != nil {
		return params, nil
	}
	resolving, ok := any(provider).(RP)
	if !ok {
		return params, nil
	}
	var zero T
	var result T
	var providerErr error
	if err := read(ctx, sc, "", resolving, func(ctx context.Context) {
		result, providerErr = handle(ctx, resolving, params)
	}); err != nil {
		return zero, err
	}
	return result, providerErr
}

func (s *DefaultLanguageServer) ResolveCodeAction(ctx context.Context, params *lsp.CodeAction) (*lsp.CodeAction, error) {
	return dispatchResolveRead[CodeActionProvider](s.sc, ctx, params, func(ctx context.Context, p ResolvingCodeActionProvider, params *lsp.CodeAction) (*lsp.CodeAction, error) {
		return p.HandleCodeActionResolveRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) ResolveCodeLens(ctx context.Context, params *lsp.CodeLens) (*lsp.CodeLens, error) {
	return dispatchResolveRead[CodeLensProvider](s.sc, ctx, params, func(ctx context.Context, p ResolvingCodeLensProvider, params *lsp.CodeLens) (*lsp.CodeLens, error) {
		return p.HandleCodeLensResolveRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) ResolveCompletionItem(ctx context.Context, params *lsp.CompletionItem) (*lsp.CompletionItem, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) ResolveDocumentLink(ctx context.Context, params *lsp.DocumentLink) (*lsp.DocumentLink, error) {
	return dispatchResolveRead[DocumentLinkProvider](s.sc, ctx, params, func(ctx context.Context, p ResolvingDocumentLinkProvider, params *lsp.DocumentLink) (*lsp.DocumentLink, error) {
		return p.HandleDocumentLinkResolveRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Resolve(ctx context.Context, params *lsp.InlayHint) (*lsp.InlayHint, error) {
	return dispatchResolveRead[InlayHintProvider](s.sc, ctx, params, func(ctx context.Context, p ResolvingInlayHintProvider, params *lsp.InlayHint) (*lsp.InlayHint, error) {
		return p.HandleInlayHintResolveRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) DidChangeNotebookDocument(ctx context.Context, params *lsp.DidChangeNotebookDocumentParams) error {
	return nil
}
func (s *DefaultLanguageServer) DidCloseNotebookDocument(ctx context.Context, params *lsp.DidCloseNotebookDocumentParams) error {
	return nil
}
func (s *DefaultLanguageServer) DidOpenNotebookDocument(ctx context.Context, params *lsp.DidOpenNotebookDocumentParams) error {
	return nil
}
func (s *DefaultLanguageServer) DidSaveNotebookDocument(ctx context.Context, params *lsp.DidSaveNotebookDocumentParams) error {
	return nil
}
func (s *DefaultLanguageServer) CodeAction(ctx context.Context, params *lsp.CodeActionParams) ([]lsp.CodeAction, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p CodeActionProvider) ([]lsp.CodeAction, error) {
		return p.HandleCodeActionRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) CodeLens(ctx context.Context, params *lsp.CodeLensParams) ([]lsp.CodeLens, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p CodeLensProvider) ([]lsp.CodeLens, error) {
		return p.HandleCodeLensRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) ColorPresentation(ctx context.Context, params *lsp.ColorPresentationParams) ([]lsp.ColorPresentation, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) Declaration(ctx context.Context, params *lsp.DeclarationParams) ([]lsp.DefinitionLink, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p DeclarationProvider) ([]lsp.DefinitionLink, error) {
		return p.HandleDeclarationRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Diagnostic(ctx context.Context, params *lsp.DocumentDiagnosticParams) (*lsp.DocumentDiagnosticReport, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) DocumentColor(ctx context.Context, params *lsp.DocumentColorParams) ([]lsp.ColorInformation, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) DocumentHighlight(ctx context.Context, params *lsp.DocumentHighlightParams) ([]lsp.DocumentHighlight, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p DocumentHighlightProvider) ([]lsp.DocumentHighlight, error) {
		return p.HandleDocumentHighlightRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) DocumentLink(ctx context.Context, params *lsp.DocumentLinkParams) ([]lsp.DocumentLink, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p DocumentLinkProvider) ([]lsp.DocumentLink, error) {
		return p.HandleDocumentLinkRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) DocumentSymbol(ctx context.Context, params *lsp.DocumentSymbolParams) ([]any, error) {
	symbols, err := dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p DocumentSymbolProvider) ([]lsp.DocumentSymbol, error) {
		return p.HandleDocumentSymbolRequest(ctx, params)
	})
	return toAnySlice(symbols), err
}
func (s *DefaultLanguageServer) FoldingRange(ctx context.Context, params *lsp.FoldingRangeParams) ([]lsp.FoldingRange, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p FoldingRangeProvider) ([]lsp.FoldingRange, error) {
		return p.HandleFoldingRangeRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Formatting(ctx context.Context, params *lsp.DocumentFormattingParams) ([]lsp.TextEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) Hover(ctx context.Context, params *lsp.HoverParams) (*lsp.Hover, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p HoverProvider) (*lsp.Hover, error) {
		return p.HandleHoverRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Implementation(ctx context.Context, params *lsp.ImplementationParams) ([]lsp.DefinitionLink, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p ImplementationProvider) ([]lsp.DefinitionLink, error) {
		return p.HandleImplementationRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) InlayHint(ctx context.Context, params *lsp.InlayHintParams) ([]lsp.InlayHint, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p InlayHintProvider) ([]lsp.InlayHint, error) {
		return p.HandleInlayHintRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) InlineCompletion(ctx context.Context, params *lsp.InlineCompletionParams) (*lsp.ResultTextDocumentInlineCompletion, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) InlineValue(ctx context.Context, params *lsp.InlineValueParams) ([]lsp.InlineValue, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) LinkedEditingRange(ctx context.Context, params *lsp.LinkedEditingRangeParams) (*lsp.LinkedEditingRanges, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) DiagnosticWorkspace(ctx context.Context, params *lsp.WorkspaceDiagnosticParams) (*lsp.WorkspaceDiagnosticReport, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) DidChangeConfiguration(ctx context.Context, params *lsp.DidChangeConfigurationParams) error {
	return nil
}
func (s *DefaultLanguageServer) DidChangeWatchedFiles(ctx context.Context, params *lsp.DidChangeWatchedFilesParams) error {
	if fileEvents, err := s.sc.Get[FileEventHandler](); err == nil {
		fileEvents.DidChangeWatchedFiles(ctx, params)
	}
	return nil
}
func (s *DefaultLanguageServer) DidChangeWorkspaceFolders(ctx context.Context, params *lsp.DidChangeWorkspaceFoldersParams) error {
	return nil
}
func (s *DefaultLanguageServer) DidCreateFiles(ctx context.Context, params *lsp.CreateFilesParams) error {
	if fileEvents, err := s.sc.Get[FileEventHandler](); err == nil {
		fileEvents.DidCreateFiles(ctx, params)
	}
	return nil
}
func (s *DefaultLanguageServer) DidDeleteFiles(ctx context.Context, params *lsp.DeleteFilesParams) error {
	if fileEvents, err := s.sc.Get[FileEventHandler](); err == nil {
		fileEvents.DidDeleteFiles(ctx, params)
	}
	return nil
}
func (s *DefaultLanguageServer) DidRenameFiles(ctx context.Context, params *lsp.RenameFilesParams) error {
	if fileEvents, err := s.sc.Get[FileEventHandler](); err == nil {
		fileEvents.DidRenameFiles(ctx, params)
	}
	return nil
}
func (s *DefaultLanguageServer) ExecuteCommand(ctx context.Context, params *lsp.ExecuteCommandParams) (any, error) {
	provider, err := s.sc.Get[CommandProvider]()
	if err != nil {
		return nil, nil
	}
	return provider.HandleExecuteCommandRequest(ctx, params)
}
func (s *DefaultLanguageServer) Symbol(ctx context.Context, params *lsp.WorkspaceSymbolParams) ([]lsp.SymbolInformation, error) {
	// No provider registered, return empty
	return dispatchRead(s.sc, ctx, "", false, func(ctx context.Context, p WorkspaceSymbolProvider) ([]lsp.SymbolInformation, error) {
		return p.HandleWorkspaceSymbolRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) TextDocumentContent(ctx context.Context, params *lsp.TextDocumentContentParams) (*lsp.TextDocumentContentResult, error) {
	return dispatchRead(s.sc, ctx, params.URI, true, func(ctx context.Context, p TextDocumentContentProvider) (*lsp.TextDocumentContentResult, error) {
		return p.HandleTextDocumentContentRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) WillCreateFiles(ctx context.Context, params *lsp.CreateFilesParams) (*lsp.WorkspaceEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) WillDeleteFiles(ctx context.Context, params *lsp.DeleteFilesParams) (*lsp.WorkspaceEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) WillRenameFiles(ctx context.Context, params *lsp.RenameFilesParams) (*lsp.WorkspaceEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) ResolveWorkspaceSymbol(ctx context.Context, params *lsp.WorkspaceSymbol) (*lsp.WorkspaceSymbol, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) Moniker(ctx context.Context, params *lsp.MonikerParams) ([]lsp.Moniker, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) OnTypeFormatting(ctx context.Context, params *lsp.DocumentOnTypeFormattingParams) ([]lsp.TextEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) PrepareCallHierarchy(ctx context.Context, params *lsp.CallHierarchyPrepareParams) ([]lsp.CallHierarchyItem, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p CallHierarchyProvider) ([]lsp.CallHierarchyItem, error) {
		return p.HandlePrepareCallHierarchyRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) PrepareRename(ctx context.Context, params *lsp.PrepareRenameParams) (*lsp.PrepareRenameResult, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p RenameProvider) (*lsp.PrepareRenameResult, error) {
		return p.PrepareRenameRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) PrepareTypeHierarchy(ctx context.Context, params *lsp.TypeHierarchyPrepareParams) ([]lsp.TypeHierarchyItem, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p TypeHierarchyProvider) ([]lsp.TypeHierarchyItem, error) {
		return p.HandlePrepareTypeHierarchyRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) RangeFormatting(ctx context.Context, params *lsp.DocumentRangeFormattingParams) ([]lsp.TextEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) RangesFormatting(ctx context.Context, params *lsp.DocumentRangesFormattingParams) ([]lsp.TextEdit, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) Rename(ctx context.Context, params *lsp.RenameParams) (*lsp.WorkspaceEdit, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p RenameProvider) (*lsp.WorkspaceEdit, error) {
		return p.HandleRenameRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) SelectionRange(ctx context.Context, params *lsp.SelectionRangeParams) ([]lsp.SelectionRange, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) SemanticTokensFull(ctx context.Context, params *lsp.SemanticTokensParams) (*lsp.SemanticTokens, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, true, func(ctx context.Context, p SemanticTokensProvider) (*lsp.SemanticTokens, error) {
		return p.HandleSemanticTokensFullRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) SemanticTokensFullDelta(ctx context.Context, params *lsp.SemanticTokensDeltaParams) (any, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) SemanticTokensRange(ctx context.Context, params *lsp.SemanticTokensRangeParams) (*lsp.SemanticTokens, error) {
	return nil, nil
}
func (s *DefaultLanguageServer) SignatureHelp(ctx context.Context, params *lsp.SignatureHelpParams) (*lsp.SignatureHelp, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p SignatureHelpProvider) (*lsp.SignatureHelp, error) {
		return p.HandleSignatureHelpRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) TypeDefinition(ctx context.Context, params *lsp.TypeDefinitionParams) ([]lsp.DefinitionLink, error) {
	return dispatchRead(s.sc, ctx, params.TextDocument.URI, false, func(ctx context.Context, p TypeDefinitionProvider) ([]lsp.DefinitionLink, error) {
		return p.HandleTypeDefinitionRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Subtypes(ctx context.Context, params *lsp.TypeHierarchySubtypesParams) ([]lsp.TypeHierarchyItem, error) {
	return dispatchRead(s.sc, ctx, params.Item.URI, false, func(ctx context.Context, p TypeHierarchyProvider) ([]lsp.TypeHierarchyItem, error) {
		return p.HandleSubtypesRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) Supertypes(ctx context.Context, params *lsp.TypeHierarchySupertypesParams) ([]lsp.TypeHierarchyItem, error) {
	return dispatchRead(s.sc, ctx, params.Item.URI, false, func(ctx context.Context, p TypeHierarchyProvider) ([]lsp.TypeHierarchyItem, error) {
		return p.HandleSupertypesRequest(ctx, params)
	})
}
func (s *DefaultLanguageServer) WorkDoneProgressCancel(ctx context.Context, params *lsp.WorkDoneProgressCancelParams) error {
	return nil
}

// ErrExitWithoutShutdown is returned by [StartLanguageServer] if the client
// sent the exit notification without a preceding shutdown request. The LSP
// specification requires the server process to exit with code 1 in that case,
// and with code 0 if the shutdown request was received.
var ErrExitWithoutShutdown = errors.New("exit notification received without a preceding shutdown request")

// StartLanguageServer runs the language server configured in the service
// container and blocks until the client sends the LSP exit notification, the
// connection is closed, or ctx is done. A transport must be registered first,
// for example with [SetupStdioServices].
//
// It returns nil if the client sent the shutdown request before the exit
// notification or before closing the stream. Otherwise it returns
// [ErrExitWithoutShutdown], the error that ended the stream, or the error of
// ctx. A main function that exits with code 1 on an error thus exits with the
// code the LSP specification asks for.
//
// It does not wait for the stream to end, since a client may keep it open
// until the server process has exited.
func StartLanguageServer(ctx context.Context, sc *service.Container) error {
	dialer, err := sc.Get[jsonrpc2.Dialer]()
	if err != nil {
		return err
	}
	binder, err := sc.Get[jsonrpc2.Binder]()
	if err != nil {
		return err
	}

	// Create a connection using the configured dialer and binder
	conn, err := jsonrpc2.Dial(ctx, dialer, binder)
	if err != nil {
		return err
	}
	// Run exit handling
	var exited <-chan struct{}
	connection, err := sc.Get[*Connection]()
	if err == nil {
		exited = connection.Exited()
	}
	closed := make(chan error, 1)
	go func() { closed <- conn.Wait() }()

	// Closing the connection must not be waited for: it waits for the running
	// handlers, the exit handler among them, and for reading from the stream
	// to return, which for a stream like stdin only happens when the client
	// closes it (closing the stdio transport does not interrupt the read).
	closeConn := func() { go func() { _ = conn.Close() }() }

	select {
	case <-exited:
	case <-ctx.Done():
		closeConn()
		return ctx.Err()
	case err := <-closed:
		if errors.Is(err, io.EOF) && connection != nil && connection.ShutdownReceived() {
			// The client closed the stream after an orderly shutdown,
			// instead of sending the exit notification.
			return nil
		}
		return err
	}
	closeConn()
	if !connection.ShutdownReceived() {
		return ErrExitWithoutShutdown
	}
	return nil
}

// toAnySlice converts []lsp.DocumentSymbol to []any for the LSP response.
func toAnySlice(symbols []lsp.DocumentSymbol) []any {
	result := make([]any, len(symbols))
	for i, sym := range symbols {
		result[i] = sym
	}
	return result
}

// DefaultBinder is the default implementation of the [jsonrpc2.Binder]
// interface. When the connection is established, it stores it in the
// [Connection] service and attaches the [lsp.Server] from the service
// container as the message handler, wrapped in [RecoverHandler] and
// [LifecycleHandler].
type DefaultBinder struct {
	sc *service.Container
}

// NewDefaultBinder creates a new [DefaultBinder].
func NewDefaultBinder(sc *service.Container) *DefaultBinder {
	return &DefaultBinder{sc: sc}
}

// NewDefaultBinder creates a new [DefaultBinder], that supports cancellation and concurrent requests.
func NewDefaultAsyncCancelBinder(sc *service.Container) jsonrpc2.Binder {
	return lsp.CancelBinder(lsp.AsyncBinder(NewDefaultBinder(sc)))
}

func (b *DefaultBinder) Bind(ctx context.Context, conn *jsonrpc2.Connection) (jsonrpc2.ConnectionOptions, error) {
	// Store the JSON-RPC connection in the service container
	connection, err := b.sc.Get[*Connection]()
	if err != nil {
		return jsonrpc2.ConnectionOptions{}, err
	}
	connection.Value = conn
	// Bind the LSP server implementation from the service container to the connection
	server, err := b.sc.Get[lsp.Server]()
	if err != nil {
		return jsonrpc2.ConnectionOptions{}, err
	}
	return jsonrpc2.ConnectionOptions{
		Handler: LifecycleHandler(connection, RecoverHandler(lsp.ServerHandler(server))),
	}, nil
}

// LifecycleHandler wraps handler so that the shutdown request and the exit
// notification are recorded in connection, whatever the [lsp.Server] behind
// handler does with them: a shutdown request that handler answered without an
// error calls [Connection.SetShutdown], and an exit notification calls
// [Connection.Exit] once handler has returned, also if it failed.
// [StartLanguageServer] relies on both to return and to choose its result.
func LifecycleHandler(connection *Connection, handler jsonrpc2.Handler) jsonrpc2.Handler {
	return jsonrpc2.HandlerFunc(func(ctx context.Context, req *jsonrpc2.Request) (any, error) {
		switch req.Method {
		case "shutdown":
			result, err := handler.Handle(ctx, req)
			if err == nil {
				connection.SetShutdown()
			}
			return result, err
		case "exit":
			// The connection cannot be closed here: closing waits for the
			// running handlers, and this is one of them.
			defer connection.Exit()
		}
		return handler.Handle(ctx, req)
	})
}

// RecoverHandler wraps handler so that a panic while handling a message does
// not end the language server: it logs the panic with its stack trace and
// answers a request with an internal error.
func RecoverHandler(handler jsonrpc2.Handler) jsonrpc2.Handler {
	return jsonrpc2.HandlerFunc(func(ctx context.Context, req *jsonrpc2.Request) (result any, err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic while handling %q: %v\n%s", req.Method, r, debug.Stack())
				result, err = nil, fmt.Errorf("%w: %q panicked: %v", jsonrpc2.ErrInternal, req.Method, r)
			}
		}()
		return handler.Handle(ctx, req)
	})
}
