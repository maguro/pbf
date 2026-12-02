// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package model

// Tag is one key and its value.
type Tag struct {
	Key   string
	Value string
}

// Tags holds the tags of an entity in order. The OSM data model allows a key
// only one time in an entity. Tags does not check this rule.
type Tags []Tag

// Find returns the value of the first tag that has the key. If no tag has the
// key, Find returns an empty string.
func (ts Tags) Find(key string) string {
	for _, t := range ts {
		if t.Key == key {
			return t.Value
		}
	}

	return ""
}

// HasTag returns true if a tag has the key.
func (ts Tags) HasTag(key string) bool {
	for _, t := range ts {
		if t.Key == key {
			return true
		}
	}

	return false
}

// Map returns a new map of the tags. If a key occurs more than one time, the
// map holds the value of the first tag that has the key, as Find does.
func (ts Tags) Map() map[string]string {
	m := make(map[string]string, len(ts))
	for _, t := range ts {
		if _, ok := m[t.Key]; !ok {
			m[t.Key] = t.Value
		}
	}

	return m
}
