// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"bufio"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"m4o.io/pbf/v2/internal/core"
	"m4o.io/pbf/v2/internal/pb"
	"m4o.io/pbf/v2/model"
)

// The tests in this file compare parsePrimitiveBlock with protoParseBlock.
// protoParseBlock decodes a block with proto.Unmarshal and the generated
// types of package pb.

var protoTestFiles = []string{
	"../../testdata/sample.osm.pbf",
	"../../testdata/edge-cases.osm.pbf",
}

func TestParsePrimitiveBlockMatchesProtoOnTestFiles(t *testing.T) {
	t.Parallel()

	for _, path := range protoTestFiles {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			for i, block := range readBlocks(t, path) {
				want, err := protoParseBlock(block)
				require.NoError(t, err)

				got, err := parsePrimitiveBlock(block)
				require.NoError(t, err)

				require.Equal(t, want, got, "block %d", i)
			}
		})
	}
}

func TestParsePrimitiveBlockMatchesProtoOnEdgeCases(t *testing.T) {
	t.Parallel()

	emptyTable := field(1, field(1, nil))
	node := message(
		varint(1, protowire.EncodeZigZag(42)), // id
		varint(8, 0),                          // lat
		varint(9, 0),                          // lon
	)

	tests := []struct {
		name  string
		block []byte
	}{
		{
			name:  "no string table",
			block: field(2, field(1, node)),
		},
		{
			name:  "node without lat",
			block: message(emptyTable, field(2, field(1, varint(1, 2)))),
		},
		{
			name:  "node id with the bytes wire type",
			block: message(emptyTable, field(2, field(1, message(field(1, nil), varint(8, 0), varint(9, 0))))),
		},
		{
			name:  "truncated packed field",
			block: message(emptyTable, field(2, field(2, field(1, []byte{0x80})))),
		},
		{
			name:  "change set without id",
			block: message(emptyTable, field(2, field(5, nil))),
		},
		{
			name:  "string table in two parts",
			block: message(field(1, field(1, nil)), field(1, field(1, []byte("k"))), field(2, field(1, node))),
		},
		{
			name:  "info without version",
			block: message(emptyTable, field(2, field(1, message(node, field(4, varint(3, 7)))))),
		},
		{
			name:  "info in two parts",
			block: message(emptyTable, field(2, field(1, message(node, field(4, varint(1, 3)), field(4, varint(6, 0)))))),
		},
		{
			name: "dense nodes in two parts",
			block: message(emptyTable, field(2, message(
				field(2, message(field(1, packedZigZag(1)), field(8, packedZigZag(0)), field(9, packedZigZag(0)))),
				field(2, message(field(1, packedZigZag(1)), field(8, packedZigZag(0)), field(9, packedZigZag(0)))),
			))),
		},
		{
			name: "unpacked repeated fields",
			block: message(field(1, message(field(1, nil), field(1, []byte("k")))), field(2, field(3, message(
				varint(1, 9), // id
				varint(2, 1), // keys
				varint(3, 1), // vals
				varint(8, protowire.EncodeZigZag(5)),
				varint(8, protowire.EncodeZigZag(-2)),
			)))),
		},
		{
			name: "group with a way before its nodes",
			block: message(emptyTable, field(2, message(
				field(3, varint(1, 9)),
				field(1, node),
			))),
		},
		{
			name:  "unknown fields",
			block: message(emptyTable, varint(99, 1), field(2, message(varint(7, 1), field(1, message(node, varint(30, 1)))))),
		},
		{
			name:  "scalar block fields",
			block: message(emptyTable, varint(17, 1000), varint(18, 1), varint(19, 7), varint(20, 9), field(2, field(1, node))),
		},
		{
			name:  "dense nodes without dense info",
			block: message(emptyTable, field(2, field(2, message(field(1, packedZigZag(1)), field(8, packedZigZag(0)), field(9, packedZigZag(0)))))),
		},
		{
			name:  "string index out of range",
			block: message(emptyTable, field(2, field(1, message(node, field(2, packedVarint(4)), field(3, packedVarint(4)))))),
		},
		{
			name: "string index out of range before a truncated group",
			block: message(emptyTable,
				field(2, field(1, message(node, field(2, packedVarint(4)), field(3, packedVarint(4))))),
				field(2, field(2, field(1, []byte{0x80}))),
			),
		},
		{
			name: "relation with bad tag key and short roles_sid",
			block: message(emptyTable, field(2, field(4, message(
				varint(1, 1),                  // id
				field(2, packedVarint(5)),     // keys
				field(3, packedVarint(0)),     // vals
				field(8, packedVarint(0)),     // roles_sid
				field(9, packedZigZag(1, 1)),  // memids
				field(10, packedVarint(0, 0)), // types
			)))),
		},
		{
			name:  "field number out of range",
			block: message(emptyTable, varint(protowire.MaxValidNumber+1, 1)),
		},
		{
			name:  "invalid wire type",
			block: append(message(emptyTable), 0x0f),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertSameOutcome(t, tc.block)
		})
	}
}

// TestParsePrimitiveBlockKeepsDenseVersions decodes a file that another tool
// wrote. DenseInfo.version holds absolute values, and the other DenseInfo
// arrays hold deltas.
func TestParsePrimitiveBlockKeepsDenseVersions(t *testing.T) {
	blocks := readBlocks(t, "../../testdata/greater-london.osm.pbf")

	var checked int

	for _, block := range blocks {
		var raw pb.PrimitiveBlock
		require.NoError(t, proto.Unmarshal(block, &raw))

		var want []int32
		for _, g := range raw.GetPrimitivegroup() {
			require.Empty(t, g.GetNodes(), "the test compares dense nodes only")
			want = append(want, g.GetDense().GetDenseinfo().GetVersion()...)
		}

		if len(want) == 0 {
			continue
		}

		entities, err := parsePrimitiveBlock(block)
		require.NoError(t, err)

		var got []int32
		for _, e := range entities {
			if n, ok := e.(*model.Node); ok {
				if info, ok := n.GetInfo(); ok {
					got = append(got, info.Version)
				}
			}
		}

		require.Equal(t, want, got)

		checked++
	}

	require.NotZero(t, checked)
}

func FuzzParsePrimitiveBlock(f *testing.F) {
	for _, path := range protoTestFiles {
		for _, block := range readBlocks(f, path) {
			f.Add(block)
		}
	}

	f.Fuzz(func(t *testing.T, block []byte) {
		assertSameOutcome(t, block)
	})
}

// assertSameOutcome checks that parsePrimitiveBlock and protoParseBlock both
// panic, both return an error, or both return the same entities for block.
func assertSameOutcome(t *testing.T, block []byte) {
	t.Helper()

	want, wantErr, wantPanic := outcome(func() ([]model.Entity, error) { return protoParseBlock(block) })
	got, gotErr, gotPanic := outcome(func() ([]model.Entity, error) { return parsePrimitiveBlock(block) })

	require.Equal(t, wantPanic, gotPanic, "panic")

	if wantPanic {
		return
	}

	require.Equal(t, wantErr != nil, gotErr != nil, "error: want %v, got %v", wantErr, gotErr)
	assert.Equal(t, want, got)
}

// outcome calls parse. It returns the result of parse, and it reports whether
// parse panicked.
func outcome(parse func() ([]model.Entity, error)) (entities []model.Entity, err error, panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()

	entities, err = parse()

	return entities, err, false
}

// readBlocks returns the uncompressed primitive blocks of the file at path.
func readBlocks(tb testing.TB, path string) [][]byte {
	tb.Helper()

	f, err := os.Open(path)
	require.NoError(tb, err)

	defer f.Close()

	r := bufio.NewReader(f)

	_, err = LoadHeader(r)
	require.NoError(tb, err)

	buf := core.NewPooledBuffer()

	defer buf.Close()

	var blocks [][]byte

	for {
		blob, err := readBlob(r)
		if errors.Is(err, io.EOF) {
			return blocks
		}

		require.NoError(tb, err)

		buf.Reset()

		data, err := unpack(buf, blob)
		require.NoError(tb, err)

		blocks = append(blocks, append([]byte(nil), data...))
	}
}

// protoParseBlock decodes block with proto.Unmarshal.
func protoParseBlock(block []byte) ([]model.Entity, error) {
	blk := &pb.PrimitiveBlock{}
	if err := proto.Unmarshal(block, blk); err != nil {
		return nil, err
	}

	c := &blockContext{
		strings:         blk.GetStringtable().GetS(),
		granularity:     blk.GetGranularity(),
		latOffset:       blk.GetLatOffset(),
		lonOffset:       blk.GetLonOffset(),
		dateGranularity: blk.GetDateGranularity(),
	}

	entities := make([]model.Entity, 0)

	for _, pg := range blk.GetPrimitivegroup() {
		for _, node := range pg.GetNodes() {
			tags, err := c.decodeTags(node.GetKeys(), node.GetVals())
			if err != nil {
				return nil, err
			}

			n := &model.Node{
				ID:   model.ID(node.GetId()),
				Tags: tags,
				Lat:  model.ToDegrees(c.latOffset, c.granularity, node.GetLat()),
				Lon:  model.ToDegrees(c.lonOffset, c.granularity, node.GetLon()),
			}
			if err := setProtoInfo(c, n, node.GetInfo()); err != nil {
				return nil, err
			}

			entities = append(entities, n)
		}

		dense, err := protoDenseNodes(c, pg.GetDense())
		if err != nil {
			return nil, err
		}

		entities = append(entities, dense...)

		for _, way := range pg.GetWays() {
			nodeIDs := make([]model.ID, len(way.GetRefs()))

			var nodeID int64

			for j, delta := range way.GetRefs() {
				nodeID += delta
				nodeIDs[j] = model.ID(nodeID)
			}

			tags, err := c.decodeTags(way.GetKeys(), way.GetVals())
			if err != nil {
				return nil, err
			}

			w := &model.Way{
				ID:      model.ID(way.GetId()),
				Tags:    tags,
				NodeIDs: nodeIDs,
			}
			if err := setProtoInfo(c, w, way.GetInfo()); err != nil {
				return nil, err
			}

			entities = append(entities, w)
		}

		for _, relation := range pg.GetRelations() {
			tags, err := c.decodeTags(relation.GetKeys(), relation.GetVals())
			if err != nil {
				return nil, err
			}

			members, err := protoMembers(c, relation)
			if err != nil {
				return nil, err
			}

			r := &model.Relation{
				ID:      model.ID(relation.GetId()),
				Tags:    tags,
				Members: members,
			}
			if err := setProtoInfo(c, r, relation.GetInfo()); err != nil {
				return nil, err
			}

			entities = append(entities, r)
		}
	}

	return entities, nil
}

func protoMembers(c *blockContext, relation *pb.Relation) ([]model.Member, error) {
	members := make([]model.Member, len(relation.GetMemids()))

	var memid int64

	for i, delta := range relation.GetMemids() {
		memid += delta

		role, err := stringAt(c.strings, relation.GetRolesSid()[i])
		if err != nil {
			return nil, err
		}

		members[i] = model.Member{
			ID:   model.ID(memid),
			Type: decodeMemberType(relation.GetTypes()[i]),
			Role: role,
		}
	}

	return members, nil
}

func protoDenseNodes(c *blockContext, nodes *pb.DenseNodes) ([]model.Entity, error) {
	di := nodes.GetDenseinfo()

	uids := make([]model.UID, len(di.GetUid()))
	for i, uid := range di.GetUid() {
		uids[i] = model.UID(uid)
	}

	var dic *denseInfoContext

	if di != nil {
		n := len(nodes.GetId())
		for _, l := range []int{
			len(di.GetVersion()), len(uids), len(di.GetTimestamp()),
			len(di.GetChangeset()), len(di.GetUserSid()), len(di.GetVisible()),
		} {
			if l != 0 && l != n {
				return nil, errDenseInfoLength
			}
		}

		dic = &denseInfoContext{
			dateGranularity: c.dateGranularity,
			strings:         c.strings,
			versions:        di.GetVersion(),
			uids:            uids,
			timestamps:      di.GetTimestamp(),
			changesets:      di.GetChangeset(),
			userSids:        di.GetUserSid(),
		}

		if len(di.GetVisible()) != 0 {
			dic.visibilities = di.GetVisible()
		}
	}

	tic := c.newTagsContext(nodes.GetKeysVals())
	lats := nodes.GetLat()
	lons := nodes.GetLon()
	entities := make([]model.Entity, 0, len(nodes.GetId()))

	var id, lat, lon int64

	for i, delta := range nodes.GetId() {
		id += delta
		lat += lats[i]
		lon += lons[i]

		tags, err := tic.decodeTags()
		if err != nil {
			return nil, err
		}

		n := &model.Node{
			ID:   model.ID(id),
			Tags: tags,
			Lat:  model.ToDegrees(c.latOffset, c.granularity, lat),
			Lon:  model.ToDegrees(c.lonOffset, c.granularity, lon),
		}

		if dic != nil {
			info, err := dic.decodeInfo(i)
			if err != nil {
				return nil, err
			}

			n.SetInfo(info)
		}

		entities = append(entities, n)
	}

	return entities, nil
}

// setProtoInfo sets the Info of e from info. It does nothing if info is nil.
func setProtoInfo(c *blockContext, e interface{ SetInfo(info model.Info) }, info *pb.Info) error {
	if info == nil {
		return nil
	}

	i, err := protoInfo(c, info)
	if err != nil {
		return err
	}

	e.SetInfo(i)

	return nil
}

func protoInfo(c *blockContext, info *pb.Info) (model.Info, error) {
	user, err := stringAt(c.strings, info.GetUserSid())
	if err != nil {
		return model.Info{}, err
	}

	i := model.Info{
		Version:   info.GetVersion(),
		UID:       model.UID(info.GetUid()),
		Timestamp: toTimestamp(c.dateGranularity, info.GetTimestamp()),
		Changeset: info.GetChangeset(),
		User:      user,
		Visible:   true,
	}

	if info.Visible != nil {
		i.Visible = info.GetVisible()
	}

	return i, nil
}
