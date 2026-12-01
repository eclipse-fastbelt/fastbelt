// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package ast

// Node is implemented by every node of the AST mirror. All nodes and unions
// are sealed interfaces, such as [ParserRule] or [AbstractRule].
type Node interface {
	isNode()

	// Container returns the node containing this one, or nil for the
	// [Grammar] root.
	Container() Node
	// Location returns the source range of the whole node in its original
	// .fb file. See the package documentation for nodes without a source.
	Location() Location
}
