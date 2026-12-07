// Copyright 2017-24 the original author or authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pbf

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"m4o.io/pbf/protobuf"
)

func TestParsePrimitiveBlockRejectsStringIndex(t *testing.T) {
	denseInfo := func(userSid int32) *protobuf.DenseInfo {
		return &protobuf.DenseInfo{
			Version:   []int32{1},
			Timestamp: []int64{0},
			Changeset: []int64{0},
			Uid:       []int32{0},
			UserSid:   []int32{userSid},
		}
	}

	tests := []struct {
		name  string
		group *protobuf.PrimitiveGroup
	}{
		{
			name:  "node key",
			group: &protobuf.PrimitiveGroup{Nodes: []*protobuf.Node{{Id: proto.Int64(1), Lat: proto.Int64(0), Lon: proto.Int64(0), Keys: []uint32{5}, Vals: []uint32{0}}}},
		},
		{
			name:  "node user",
			group: &protobuf.PrimitiveGroup{Nodes: []*protobuf.Node{{Id: proto.Int64(1), Lat: proto.Int64(0), Lon: proto.Int64(0), Info: &protobuf.Info{UserSid: proto.Int32(9)}}}},
		},
		{
			name: "dense node key",
			group: &protobuf.PrimitiveGroup{Dense: &protobuf.DenseNodes{
				Id: []int64{1}, Lat: []int64{0}, Lon: []int64{0}, KeysVals: []int32{5, 0, 0}, Denseinfo: denseInfo(0),
			}},
		},
		{
			name: "dense node user",
			group: &protobuf.PrimitiveGroup{Dense: &protobuf.DenseNodes{
				Id: []int64{1}, Lat: []int64{0}, Lon: []int64{0}, Denseinfo: denseInfo(-1),
			}},
		},
		{
			name:  "way value",
			group: &protobuf.PrimitiveGroup{Ways: []*protobuf.Way{{Id: proto.Int64(1), Keys: []uint32{0}, Vals: []uint32{5}}}},
		},
		{
			name: "relation role",
			group: &protobuf.PrimitiveGroup{Relations: []*protobuf.Relation{{
				Id: proto.Int64(1), RolesSid: []int32{5}, Memids: []int64{1}, Types: []protobuf.Relation_MemberType{protobuf.Relation_NODE},
			}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf, err := proto.Marshal(&protobuf.PrimitiveBlock{
				Stringtable:    &protobuf.StringTable{S: []string{""}},
				Primitivegroup: []*protobuf.PrimitiveGroup{tt.group},
			})
			require.NoError(t, err)

			_, err = parsePrimitiveBlock(buf)
			require.ErrorIs(t, err, errStringIndex)
		})
	}
}

func TestParsePrimitiveBlockDecodesDenseInfoArrays(t *testing.T) {
	dense := func(di *protobuf.DenseInfo) *protobuf.PrimitiveGroup {
		return &protobuf.PrimitiveGroup{Dense: &protobuf.DenseNodes{
			Id: []int64{1, 1}, Lat: []int64{0, 0}, Lon: []int64{0, 0}, Denseinfo: di,
		}}
	}

	tests := []struct {
		name     string
		group    *protobuf.PrimitiveGroup
		wantInfo []*Info
		wantErr  error
	}{
		{
			name:  "no dense info",
			group: dense(nil),
			wantInfo: []*Info{
				{Visible: true},
				{Visible: true},
			},
		},
		{
			name:  "version and timestamp only",
			group: dense(&protobuf.DenseInfo{Version: []int32{1, 1}, Timestamp: []int64{5, 1}}),
			wantInfo: []*Info{
				{Version: 1, Timestamp: time.Unix(5, 0).UTC(), Visible: true},
				{Version: 2, Timestamp: time.Unix(6, 0).UTC(), Visible: true},
			},
		},
		{
			name:  "no version",
			group: dense(&protobuf.DenseInfo{Uid: []int32{7, 1}}),
			wantInfo: []*Info{
				{Version: -1, UID: 7, Timestamp: time.Unix(0, 0).UTC(), Visible: true},
				{Version: -1, UID: 8, Timestamp: time.Unix(0, 0).UTC(), Visible: true},
			},
		},
		{
			name:    "short array",
			group:   dense(&protobuf.DenseInfo{Version: []int32{1}}),
			wantErr: errDenseInfoLength,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf, err := proto.Marshal(&protobuf.PrimitiveBlock{
				Stringtable:    &protobuf.StringTable{S: []string{""}},
				Primitivegroup: []*protobuf.PrimitiveGroup{tt.group},
			})
			require.NoError(t, err)

			objects, err := parsePrimitiveBlock(buf)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			require.Len(t, objects, 2)

			for i, o := range objects {
				n, ok := o.(*Node)
				require.True(t, ok)
				assert.Equal(t, tt.wantInfo[i], n.Info)
			}
		})
	}
}
