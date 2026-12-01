// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package encoder

import "sort"

const (
	notUsed = ""
)

// Strings collects the unique strings of a primitive block. Make a Strings
// with NewStrings.
type Strings struct {
	valid bool
	tbl   map[string]struct{}
}

// Table is the sorted string table of a primitive block. Make a Table with
// Strings.CalcTable.
type Table struct {
	valid   bool
	tbl     map[string]int32
	strings []string
}

// NewStrings returns an empty Strings.
func NewStrings() *Strings {
	s := &Strings{
		valid: true,
		tbl:   make(map[string]struct{}),
	}

	return s
}

// Add puts value in s. Add does nothing if s already holds value. Add panics if
// NewStrings did not make s.
func (s *Strings) Add(value string) {
	if !s.valid {
		panic("Strings in an invalid state")
	}

	s.tbl[value] = struct{}{}
}

// CalcTable returns a Table that holds the strings of s in sorted order. Index
// 0 always holds an empty string. CalcTable panics if NewStrings did not make
// s.
func (s *Strings) CalcTable() *Table {
	if !s.valid {
		panic("Strings in an invalid state")
	}

	strings := make([]string, 0, len(s.tbl)+1)

	// Index 0 is used by pb.DenseNodes to encode tags.  We insert an empty
	// string that will be at index 0 after the array has been sorted.
	strings = append(strings, notUsed)

	for k := range s.tbl {
		strings = append(strings, k)
	}

	sort.Strings(strings)

	tbl := make(map[string]int32, len(strings))
	for i, k := range strings {
		tbl[k] = int32(i)
	}

	return &Table{
		valid:   true,
		tbl:     tbl,
		strings: strings,
	}
}

// IndexOf returns the index of value in t. IndexOf panics if t does not hold
// value, or if CalcTable did not make t.
func (t *Table) IndexOf(value string) int32 {
	if !t.valid {
		panic("Table is in an invalid state")
	}

	if index, ok := t.tbl[value]; !ok {
		panic("Index does not exist")
	} else {
		return index
	}
}

// AsArray returns the strings of t in index order. The caller must not change
// the slice. AsArray panics if CalcTable did not make t.
func (t *Table) AsArray() []string {
	if !t.valid {
		panic("Table is in an invalid state")
	}

	return t.strings
}
