// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package types

// The interfaces of this package are sealed: each has an unexported marker
// method, so that only types embedding the matching seal implement it. The
// seals are embedded by Fastbelt's implementations of the artifacts; they are
// not meant for use by plugins.

// TypeSeal is embedded by the implementations of [Type]. It is not meant for
// use by plugins.
type TypeSeal struct{}

func (TypeSeal) isType() {}

// FieldSeal is embedded by the implementations of [Field]. It is not meant
// for use by plugins.
type FieldSeal struct{}

func (FieldSeal) isField() {}

// FieldTypeSeal is embedded by the implementations of [FieldType]. It is not
// meant for use by plugins.
type FieldTypeSeal struct{}

func (FieldTypeSeal) isFieldType() {}
