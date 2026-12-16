// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package ast

// SourceFile is a .fb grammar file of the build.
type SourceFile interface {
	isSourceFile()

	// Path returns the absolute path of the .fb file.
	Path() string
	// Text returns the full file content.
	Text() string
	// LineColumn returns the 1-based line and the 1-based column of a byte
	// offset into Text, for example to print "path:line:col" messages.
	//
	// Note the units: offset is in bytes (like [Location]), the column is in
	// runes. Line breaks are \n, \r\n and \r; offsets inside a line break
	// belong to the line it ends. offset is clamped to [0, len(Text())].
	LineColumn(offset int) (line, col int)
}

// Location is a byte range in a source file.
//
// Start and End are byte offsets into Source.Text() (Start inclusive, End
// exclusive), as produced by the parser, so that Source.Text()[Start:End] is
// the located text. Use [SourceFile.LineColumn] to turn an offset into a line
// and a rune column.
type Location struct {
	// Source is the file the range points into. It is nil for nodes without a
	// single source, such as the merged Grammar root of a multi-file grammar.
	Source SourceFile
	// Start is the inclusive start byte offset.
	Start int
	// End is the exclusive end byte offset.
	End int
}

// Text returns the located text, Source.Text()[Start:End], or "" if Source is
// nil.
func (l Location) Text() string {
	if l.Source == nil {
		return ""
	}
	return l.Source.Text()[l.Start:l.End]
}
