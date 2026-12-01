// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

// Package astinit lets the build in [typefox.dev/fastbelt/cmd] set the
// unexported state of [typefox.dev/fastbelt/pluginapi.BuildArtifacts].
//
// It holds only func variables with any parameters and imports nothing, so
// that pluginapi can import it without a cycle. pluginapi fills the variables
// in its init function; the build calls them. Being internal, the package is
// not reachable for plugin authors.
package astinit

// SetTokenDeclarations sets the map behind
// pluginapi.BuildArtifacts.TokenDeclaration. artifacts is a
// *pluginapi.BuildArtifacts, declarations a
// map[tokens.TokenType]ast.TokenDeclaration. Set by pluginapi.
var SetTokenDeclarations func(artifacts, declarations any)
