// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package pluginapi

// The interfaces of this package, except [Plugin], are sealed: each has an
// unexported marker method, so that only types embedding the matching seal
// implement it. The seals are embedded by Fastbelt's implementations of the
// artifacts; they are not meant for use by plugins.

// BuildArtifactsSeal is embedded by the implementations of [BuildArtifacts].
// It is not meant for use by plugins.
type BuildArtifactsSeal struct{}

func (BuildArtifactsSeal) isBuildArtifacts() {}

// LanguageSeal is embedded by the implementations of [Language]. It is not
// meant for use by plugins.
type LanguageSeal struct{}

func (LanguageSeal) isLanguage() {}
