// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"m4o.io/pbf/v2/model"
)

// TestParsePrimitiveBlockDecodesNonDenseNode encodes the block by hand, with
// the field numbers of the canonical osmformat.proto, so that the test does
// not depend on the generated code.
func TestParsePrimitiveBlockDecodesNonDenseNode(t *testing.T) {
	var info []byte
	info = protowire.AppendTag(info, 1, protowire.VarintType) // version
	info = protowire.AppendVarint(info, 3)

	var node []byte
	node = protowire.AppendTag(node, 1, protowire.VarintType) // id
	node = protowire.AppendVarint(node, protowire.EncodeZigZag(42))
	node = protowire.AppendTag(node, 2, protowire.BytesType) // keys
	node = protowire.AppendBytes(node, protowire.AppendVarint(nil, 1))
	node = protowire.AppendTag(node, 3, protowire.BytesType) // vals
	node = protowire.AppendBytes(node, protowire.AppendVarint(nil, 2))
	node = protowire.AppendTag(node, 4, protowire.BytesType) // info
	node = protowire.AppendBytes(node, info)
	node = protowire.AppendTag(node, 8, protowire.VarintType) // lat
	node = protowire.AppendVarint(node, protowire.EncodeZigZag(515_000_000))
	node = protowire.AppendTag(node, 9, protowire.VarintType) // lon
	node = protowire.AppendVarint(node, protowire.EncodeZigZag(-1_000_000))

	var group []byte
	group = protowire.AppendTag(group, 1, protowire.BytesType) // nodes
	group = protowire.AppendBytes(group, node)

	var table []byte
	for _, s := range []string{"", "name", "value"} {
		table = protowire.AppendTag(table, 1, protowire.BytesType) // s
		table = protowire.AppendString(table, s)
	}

	var block []byte
	block = protowire.AppendTag(block, 1, protowire.BytesType) // stringtable
	block = protowire.AppendBytes(block, table)
	block = protowire.AppendTag(block, 2, protowire.BytesType) // primitivegroup
	block = protowire.AppendBytes(block, group)

	entities, err := parsePrimitiveBlock(block)
	require.NoError(t, err)
	require.Len(t, entities, 1)

	n, ok := entities[0].(*model.Node)
	require.True(t, ok)

	assert.Equal(t, model.ID(42), n.ID)
	assert.Equal(t, model.Tags{{Key: "name", Value: "value"}}, n.Tags)
	gotInfo, ok := n.GetInfo()
	assert.True(t, ok)
	assert.Equal(t, int32(3), gotInfo.Version)
	assert.InDelta(t, 51.5, float64(n.Lat), 1e-9)
	assert.InDelta(t, -0.1, float64(n.Lon), 1e-9)
}

// TestParsePrimitiveBlockDecodesTimestampsAfter2038 uses a timestamp that is
// larger than math.MaxInt32 seconds. The canonical osmformat.proto stores it
// in an int64 field for Info and in a sint64 field for DenseInfo.
func TestParsePrimitiveBlockDecodesTimestampsAfter2038(t *testing.T) {
	const seconds = 3_000_000_000

	want := time.Unix(seconds, 0).UTC()

	tests := []struct {
		name  string
		group []byte
	}{
		{
			name: "info of a node",
			group: field(1, message( // nodes
				varint(1, protowire.EncodeZigZag(42)), // id
				field(4, varint(2, seconds)),          // info.timestamp
				varint(8, 0),                          // lat
				varint(9, 0),                          // lon
			)),
		},
		{
			name: "dense info of a dense node",
			group: field(2, message( // dense
				field(1, packedZigZag(42)), // id
				field(5, message( // denseinfo
					field(1, packedVarint(1)),       // version
					field(2, packedZigZag(seconds)), // timestamp
					field(3, packedZigZag(0)),       // changeset
					field(4, packedZigZag(0)),       // uid
					field(5, packedZigZag(0)),       // user_sid
				)),
				field(8, packedZigZag(0)), // lat
				field(9, packedZigZag(0)), // lon
			)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			block := message(
				field(1, field(1, nil)), // stringtable with the empty string
				field(2, tc.group),      // primitivegroup
			)

			entities, err := parsePrimitiveBlock(block)
			require.NoError(t, err)
			require.Len(t, entities, 1)

			info, ok := entities[0].GetInfo()
			require.True(t, ok)
			assert.Equal(t, want, info.Timestamp)
		})
	}
}

// TestParsePrimitiveBlockDecodesNodeWithNoInfoOrTags decodes a node that has
// no info field and no tags. GetInfo of the node returns false, and the node
// has nil Tags.
func TestParsePrimitiveBlockDecodesNodeWithNoInfoOrTags(t *testing.T) {
	block := message(
		field(1, field(1, nil)), // stringtable with the empty string
		field(2, field(1, message( // primitivegroup.nodes
			varint(1, protowire.EncodeZigZag(42)), // id
			varint(8, 0),                          // lat
			varint(9, 0),                          // lon
		))),
	)

	entities, err := parsePrimitiveBlock(block)
	require.NoError(t, err)
	require.Len(t, entities, 1)

	assert.Equal(t, &model.Node{ID: 42}, entities[0])
}

// TestParsePrimitiveBlockKeepsTagOrderAndRepeatedKeys decodes tags whose keys
// are not sorted, and a key that occurs two times. The decoder keeps the order
// of the file and both tags with the same key.
func TestParsePrimitiveBlockKeepsTagOrderAndRepeatedKeys(t *testing.T) {
	table := message(
		field(1, nil),         // ""
		field(1, []byte("a")), // 1
		field(1, []byte("b")), // 2
		field(1, []byte("c")), // 3
	)

	want := model.Tags{{Key: "b", Value: "a"}, {Key: "a", Value: "c"}, {Key: "b", Value: "c"}}

	tests := []struct {
		name  string
		group []byte
	}{
		{
			name: "node",
			group: field(1, message( // nodes
				varint(1, protowire.EncodeZigZag(42)), // id
				field(2, packedVarint(2, 1, 2)),       // keys
				field(3, packedVarint(1, 3, 3)),       // vals
				varint(8, 0),                          // lat
				varint(9, 0),                          // lon
			)),
		},
		{
			name: "dense node",
			group: field(2, message( // dense
				field(1, packedZigZag(42)), // id
				field(5, message( // denseinfo
					field(1, packedVarint(1)), // version
					field(2, packedZigZag(0)), // timestamp
					field(3, packedZigZag(0)), // changeset
					field(4, packedZigZag(0)), // uid
					field(5, packedZigZag(0)), // user_sid
				)),
				field(8, packedZigZag(0)),                    // lat
				field(9, packedZigZag(0)),                    // lon
				field(10, packedVarint(2, 1, 1, 3, 2, 3, 0)), // keys_vals
			)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			block := message(
				field(1, table),    // stringtable
				field(2, tc.group), // primitivegroup
			)

			entities, err := parsePrimitiveBlock(block)
			require.NoError(t, err)
			require.Len(t, entities, 1)

			assert.Equal(t, want, entities[0].GetTags())
		})
	}
}

// TestParsePrimitiveBlockSkipsChangeSets decodes a group that has a ChangeSet
// next to a node. The decoder does not return change sets.
func TestParsePrimitiveBlockSkipsChangeSets(t *testing.T) {
	group := message(
		field(1, message( // nodes
			varint(1, protowire.EncodeZigZag(42)), // id
			varint(8, 0),                          // lat
			varint(9, 0),                          // lon
		)),
		field(5, varint(1, 7)), // changesets.id
	)
	block := message(
		field(1, field(1, nil)), // stringtable with the empty string
		field(2, group),         // primitivegroup
	)

	entities, err := parsePrimitiveBlock(block)
	require.NoError(t, err)
	require.Len(t, entities, 1)

	assert.Equal(t, model.ID(42), entities[0].GetID())
}

// TestParsePrimitiveBlockRejectsStringIndex decodes a primitive block that
// has a string index outside the string table. The decoder returns an error.
// A signed index can be negative.
func TestParsePrimitiveBlockRejectsStringIndex(t *testing.T) {
	const outOfRange uint64 = 5

	// negative is the protobuf varint for an int32 value of -1.
	const negative = ^uint64(0)

	tests := []struct {
		name  string
		group []byte
		strs  int
	}{
		{
			name: "key",
			group: field(1, message( // nodes
				varint(1, protowire.EncodeZigZag(1)), // id
				field(2, packedVarint(outOfRange)),   // keys
				field(3, packedVarint(0)),            // vals
				varint(8, 0),                         // lat
				varint(9, 0),                         // lon
			)),
		},
		{
			name: "value",
			group: field(1, message( // nodes
				varint(1, protowire.EncodeZigZag(1)), // id
				field(2, packedVarint(0)),            // keys
				field(3, packedVarint(outOfRange)),   // vals
				varint(8, 0),                         // lat
				varint(9, 0),                         // lon
			)),
		},
		{
			name: "role",
			group: field(4, message( // relations
				varint(1, 1),                     // id
				field(8, packedVarint(negative)), // roles_sid
				field(9, packedZigZag(1)),        // memids
				field(10, packedVarint(0)),       // types: NODE
			)),
		},
		{
			name: "user_sid",
			group: field(1, message( // nodes
				varint(1, protowire.EncodeZigZag(1)), // id
				field(4, varint(5, outOfRange)),      // info.user_sid
				varint(8, 0),                         // lat
				varint(9, 0),                         // lon
			)),
		},
		{
			name: "dense user_sid",
			group: field(2, message( // dense
				field(1, packedZigZag(1)), // id
				field(5, message( // denseinfo
					field(1, packedVarint(1)),  // version
					field(2, packedZigZag(0)),  // timestamp
					field(3, packedZigZag(0)),  // changeset
					field(4, packedZigZag(0)),  // uid
					field(5, packedZigZag(-1)), // user_sid
				)),
				field(8, packedZigZag(0)), // lat
				field(9, packedZigZag(0)), // lon
			)),
		},
		{
			name: "dense tags",
			group: field(2, message( // dense
				field(1, packedZigZag(1)),        // id
				field(8, packedZigZag(0)),        // lat
				field(9, packedZigZag(0)),        // lon
				field(10, packedVarint(5, 0, 0)), // keys_vals: key, value, end
			)),
		},
		{
			name: "dense tag value",
			strs: 2,
			group: field(2, message( // dense
				field(1, packedZigZag(1)),               // id
				field(8, packedZigZag(0)),               // lat
				field(9, packedZigZag(0)),               // lon
				field(10, packedVarint(1, negative, 0)), // keys_vals: key, value, end
			)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := tc.strs
			if n == 0 {
				n = 1
			}

			var table []byte
			for range n {
				table = append(table, field(1, nil)...) // empty string
			}

			block := message(
				field(1, table),    // stringtable
				field(2, tc.group), // primitivegroup
			)

			_, err := parsePrimitiveBlock(block)
			require.ErrorIs(t, err, errStringIndex)
		})
	}
}

func TestParsePrimitiveBlockDecodesDenseInfoArrays(t *testing.T) {
	dense := func(denseInfo ...[]byte) []byte {
		fields := [][]byte{
			field(1, packedZigZag(1, 1)), // id
			field(8, packedZigZag(0, 0)), // lat
			field(9, packedZigZag(0, 0)), // lon
		}
		if denseInfo != nil {
			fields = append(fields, field(5, message(denseInfo...))) // denseinfo
		}

		return field(2, message(fields...)) // dense
	}

	tests := []struct {
		name     string
		group    []byte
		wantInfo []model.Info
		wantErr  error
	}{
		{
			name:  "no dense info",
			group: dense(),
		},
		{
			name: "version and timestamp only",
			group: dense(
				field(1, packedVarint(1, 1)), // version
				field(2, packedZigZag(5, 1)), // timestamp
			),
			wantInfo: []model.Info{
				{Version: 1, Timestamp: time.Unix(5, 0).UTC(), Visible: true},
				{Version: 2, Timestamp: time.Unix(6, 0).UTC(), Visible: true},
			},
		},
		{
			name: "no version",
			group: dense(
				field(4, packedZigZag(7, 1)), // uid
			),
			wantInfo: []model.Info{
				{Version: -1, UID: 7, Timestamp: time.Unix(0, 0).UTC(), Visible: true},
				{Version: -1, UID: 8, Timestamp: time.Unix(0, 0).UTC(), Visible: true},
			},
		},
		{
			name: "short array",
			group: dense(
				field(1, packedVarint(1)), // version
			),
			wantErr: errDenseInfoLength,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			block := message(
				field(1, field(1, nil)), // stringtable: one empty string
				field(2, tc.group),      // primitivegroup
			)

			entities, err := parsePrimitiveBlock(block)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			require.Len(t, entities, 2)

			for i, e := range entities {
				n, ok := e.(*model.Node)
				require.True(t, ok)

				info, ok := n.GetInfo()
				if tc.wantInfo == nil {
					assert.False(t, ok)

					continue
				}

				require.True(t, ok)
				assert.Equal(t, tc.wantInfo[i], info)
			}
		})
	}
}

func message(fields ...[]byte) []byte {
	var b []byte
	for _, f := range fields {
		b = append(b, f...)
	}

	return b
}

func field(num protowire.Number, value []byte) []byte {
	b := protowire.AppendTag(nil, num, protowire.BytesType)

	return protowire.AppendBytes(b, value)
}

func varint(num protowire.Number, value uint64) []byte {
	b := protowire.AppendTag(nil, num, protowire.VarintType)

	return protowire.AppendVarint(b, value)
}

func packedVarint(values ...uint64) []byte {
	var b []byte
	for _, v := range values {
		b = protowire.AppendVarint(b, v)
	}

	return b
}

func packedZigZag(values ...int64) []byte {
	var b []byte
	for _, v := range values {
		b = protowire.AppendVarint(b, protowire.EncodeZigZag(v))
	}

	return b
}
