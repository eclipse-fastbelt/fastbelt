// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package main

import (
	"typefox.dev/fastbelt/internal/grammar"
	"typefox.dev/fastbelt/server"
	"typefox.dev/fastbelt/util/service"
	"typefox.dev/fastbelt/workspace"
)

// CreateServices creates a service container for the grammar language to be
// used in the language server. The setup function registers the transport and
// may override services for the platform the server runs on.
func CreateServices(setup func(sc *service.Container)) *service.Container {
	sc := service.NewContainer()
	grammar.SetupServices(sc)
	grammar.SetupGeneratedServerServices(sc)
	sc.Put(grammar.NewHoverProvider(sc))
	// All .fb files of a folder form one grammar and no other folder is
	// visible to it. Loading the folder of every opened file is enough, so the
	// workspace folders are not scanned. The loader will prevent loading files
	// from directories that don't have other files open (on disk change)
	sc.Override[workspace.IncludeFilter](grammar.NewOpenDirectoryLoader(sc))
	sc.Override(workspace.NewNoopInitializer())
	server.SetupDefaultServices(sc)
	setup(sc)
	sc.Seal()
	return sc
}
