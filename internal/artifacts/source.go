// Copyright 2026 TypeFox GmbH
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.

package artifacts

import (
	"slices"
	"unicode/utf8"

	"typefox.dev/fastbelt/cmd/pluginapi/ast"
)

// sourceFileImpl implements [ast.SourceFile].
type sourceFileImpl struct {
	ast.SourceFileSeal
	path string
	text string
	// lineStarts holds the byte offset of each line start; lineStarts[0] == 0.
	lineStarts []int
}

var _ ast.SourceFile = (*sourceFileImpl)(nil)

// NewSourceFile returns a source file with a precomputed line index.
func NewSourceFile(path, text string) ast.SourceFile {
	return &sourceFileImpl{path: path, text: text, lineStarts: computeLineStarts(text)}
}

func (f *sourceFileImpl) Path() string { return f.path }
func (f *sourceFileImpl) Text() string { return f.text }

// LineColumn implements [ast.SourceFile.LineColumn].
func (f *sourceFileImpl) LineColumn(offset int) (line, col int) {
	offset = max(0, min(offset, len(f.text)))
	i, found := slices.BinarySearch(f.lineStarts, offset)
	if !found {
		i--
	}
	return i + 1, utf8.RuneCountInString(f.text[f.lineStarts[i]:offset]) + 1
}

// computeLineStarts returns the byte offset of each line start in text.
func computeLineStarts(text string) []int {
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			starts = append(starts, i+1)
		case '\n':
			starts = append(starts, i+1)
		}
	}
	return starts
}
