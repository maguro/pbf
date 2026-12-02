// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"m4o.io/pbf/v2/model"
)

func TestTags(t *testing.T) {
	tags := model.Tags{
		{Key: "name", Value: "first"},
		{Key: "empty", Value: ""},
		{Key: "name", Value: "second"},
	}

	tests := []struct {
		name    string
		tags    model.Tags
		key     string
		wantHas bool
		want    string
	}{
		{name: "first of a repeated key", tags: tags, key: "name", wantHas: true, want: "first"},
		{name: "empty value", tags: tags, key: "empty", wantHas: true, want: ""},
		{name: "missing key", tags: tags, key: "missing", wantHas: false, want: ""},
		{name: "nil tags", tags: nil, key: "name", wantHas: false, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantHas, tc.tags.HasTag(tc.key))
			assert.Equal(t, tc.want, tc.tags.Find(tc.key))
		})
	}
}

func TestTagsMap(t *testing.T) {
	tags := model.Tags{
		{Key: "name", Value: "first"},
		{Key: "empty", Value: ""},
		{Key: "name", Value: "second"},
	}

	assert.Equal(t, map[string]string{"name": "first", "empty": ""}, tags.Map())
	assert.Empty(t, model.Tags(nil).Map())
}
