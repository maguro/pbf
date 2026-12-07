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
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"m4o.io/pbf/protobuf"
)

var errStringIndex = errors.New("string table index out of range")

// errDenseInfoLength tells that an array of a DenseInfo has entries, but not
// one entry for each dense node.
var errDenseInfoLength = errors.New("dense info array length does not match node count")

func parsePrimitiveBlock(buffer []byte) ([]Object, error) {
	pb := &protobuf.PrimitiveBlock{}
	if err := proto.Unmarshal(buffer, pb); err != nil {
		return nil, err
	}

	c := newBlockContext(pb)

	elements := make([]Object, 0)
	for _, pg := range pb.GetPrimitivegroup() {
		nodes, err := c.decodeNodes(pg.GetNodes())
		if err != nil {
			return nil, err
		}

		dense, err := c.decodeDenseNodes(pg.GetDense())
		if err != nil {
			return nil, err
		}

		ways, err := c.decodeWays(pg.GetWays())
		if err != nil {
			return nil, err
		}

		relations, err := c.decodeRelations(pg.GetRelations())
		if err != nil {
			return nil, err
		}

		elements = append(elements, nodes...)
		elements = append(elements, dense...)
		elements = append(elements, ways...)
		elements = append(elements, relations...)
	}

	return elements, nil
}

// lookupString returns the entry at index i of strings. It returns an error
// that wraps errStringIndex if i is not an index of strings.
func lookupString(strings []string, i int64) (string, error) {
	if i < 0 || i >= int64(len(strings)) {
		return "", fmt.Errorf("%w: %d", errStringIndex, i)
	}

	return strings[i], nil
}

func (c *blockContext) decodeNodes(nodes []*protobuf.Node) ([]Object, error) {
	elements := make([]Object, len(nodes))

	for i, node := range nodes {
		tags, err := c.decodeTags(node.GetKeys(), node.GetVals())
		if err != nil {
			return nil, err
		}

		info, err := c.decodeInfo(node.GetInfo())
		if err != nil {
			return nil, err
		}

		elements[i] = &Node{
			ID:   uint64(node.GetId()),
			Tags: tags,
			Info: info,
			Lat:  toDegrees(c.latOffset, c.granularity, node.GetLat()),
			Lon:  toDegrees(c.lonOffset, c.granularity, node.GetLon()),
		}
	}

	return elements, nil
}

func (c *blockContext) decodeDenseNodes(nodes *protobuf.DenseNodes) ([]Object, error) {
	ids := nodes.GetId()
	elements := make([]Object, len(ids))

	tic := c.newTagsContext(nodes.GetKeysVals())
	dic, err := c.newDenseInfoContext(nodes.GetDenseinfo(), len(ids))
	if err != nil {
		return nil, err
	}

	lats := nodes.GetLat()
	lons := nodes.GetLon()

	var id, lat, lon int64
	for i := range ids {
		id = ids[i] + id
		lat = lats[i] + lat
		lon = lons[i] + lon

		tags, err := tic.decodeTags()
		if err != nil {
			return nil, err
		}

		info, err := dic.decodeInfo(i)
		if err != nil {
			return nil, err
		}

		elements[i] = &Node{
			ID:   uint64(id),
			Tags: tags,
			Info: info,
			Lat:  toDegrees(c.latOffset, c.granularity, lat),
			Lon:  toDegrees(c.lonOffset, c.granularity, lon),
		}
	}

	return elements, nil
}

func (c *blockContext) decodeWays(nodes []*protobuf.Way) ([]Object, error) {
	elements := make([]Object, len(nodes))

	for i, node := range nodes {
		refs := node.GetRefs()
		nodeIDs := make([]uint64, len(refs))

		var nodeID int64

		for j, delta := range refs {
			nodeID = delta + nodeID
			nodeIDs[j] = uint64(nodeID)
		}

		tags, err := c.decodeTags(node.GetKeys(), node.GetVals())
		if err != nil {
			return nil, err
		}

		info, err := c.decodeInfo(node.GetInfo())
		if err != nil {
			return nil, err
		}

		elements[i] = &Way{
			ID:      uint64(node.GetId()),
			Tags:    tags,
			NodeIDs: nodeIDs,
			Info:    info,
		}
	}

	return elements, nil
}

func (c *blockContext) decodeRelations(nodes []*protobuf.Relation) ([]Object, error) {
	elements := make([]Object, len(nodes))

	for i, node := range nodes {
		tags, err := c.decodeTags(node.GetKeys(), node.GetVals())
		if err != nil {
			return nil, err
		}

		info, err := c.decodeInfo(node.GetInfo())
		if err != nil {
			return nil, err
		}

		members, err := c.decodeMembers(node)
		if err != nil {
			return nil, err
		}

		elements[i] = &Relation{
			ID:      uint64(node.GetId()),
			Tags:    tags,
			Info:    info,
			Members: members,
		}
	}

	return elements, nil
}

func (c *blockContext) decodeMembers(node *protobuf.Relation) ([]Member, error) {
	memids := node.GetMemids()
	memtypes := node.GetTypes()
	memroles := node.GetRolesSid()
	members := make([]Member, len(memids))

	var memid int64

	for i := range memids {
		memid = memids[i] + memid

		role, err := lookupString(c.strings, int64(memroles[i]))
		if err != nil {
			return nil, err
		}

		members[i] = Member{
			ID:   uint64(memid),
			Type: decodeMemberType(memtypes[i]),
			Role: role,
		}
	}

	return members, nil
}

func (c *blockContext) decodeTags(keyIDs, valIDs []uint32) (map[string]string, error) {
	tags := make(map[string]string, len(keyIDs))

	for i, keyID := range keyIDs {
		key, err := lookupString(c.strings, int64(keyID))
		if err != nil {
			return nil, err
		}

		val, err := lookupString(c.strings, int64(valIDs[i]))
		if err != nil {
			return nil, err
		}

		tags[key] = val
	}

	return tags, nil
}

func (c *blockContext) decodeInfo(info *protobuf.Info) (*Info, error) {
	i := &Info{Visible: true}
	if info != nil {
		i.Version = info.GetVersion()
		i.Timestamp = toTimestamp(c.dateGranularity, info.GetTimestamp())
		i.Changeset = info.GetChangeset()
		i.UID = info.GetUid()

		user, err := lookupString(c.strings, int64(info.GetUserSid()))
		if err != nil {
			return nil, err
		}

		i.User = user

		if info.Visible != nil {
			i.Visible = info.GetVisible()
		}
	}

	return i, nil
}

type blockContext struct {
	strings         []string
	granularity     int32
	latOffset       int64
	lonOffset       int64
	dateGranularity int32
}

func newBlockContext(pb *protobuf.PrimitiveBlock) *blockContext {
	return &blockContext{
		strings:         pb.GetStringtable().GetS(),
		granularity:     pb.GetGranularity(),
		latOffset:       pb.GetLatOffset(),
		lonOffset:       pb.GetLonOffset(),
		dateGranularity: pb.GetDateGranularity(),
	}
}

type denseInfoContext struct {
	// absent is true if the dense nodes have no DenseInfo.
	absent bool

	version   int32
	timestamp int64
	changeset int64
	uid       int32
	userSid   int32

	dateGranularity int32
	strings         []string
	versions        []int32
	uids            []int32
	timestamps      []int64
	changesets      []int64
	userSids        []int32
	visibilities    []bool
}

// newDenseInfoContext returns the context that decodes di for n dense nodes.
// If di is nil, the context gives each node the Info that decodeInfo gives
// for a node without info. newDenseInfoContext returns an error that wraps
// errDenseInfoLength if an array of di has entries, but not n entries.
func (c *blockContext) newDenseInfoContext(di *protobuf.DenseInfo, n int) (*denseInfoContext, error) {
	for _, l := range []int{
		len(di.GetVersion()), len(di.GetUid()), len(di.GetTimestamp()),
		len(di.GetChangeset()), len(di.GetUserSid()), len(di.GetVisible()),
	} {
		if l != 0 && l != n {
			return nil, fmt.Errorf("%w: %d entries for %d nodes", errDenseInfoLength, l, n)
		}
	}

	dic := &denseInfoContext{
		absent:          di == nil,
		dateGranularity: c.dateGranularity,
		strings:         c.strings,
		versions:        di.GetVersion(),
		uids:            di.GetUid(),
		timestamps:      di.GetTimestamp(),
		changesets:      di.GetChangeset(),
		userSids:        di.GetUserSid(),
	}

	visibilities := di.GetVisible()
	if visibilities != nil && len(visibilities) == 0 {
		dic.visibilities = nil
	} else {
		dic.visibilities = visibilities
	}

	return dic, nil
}

// decodeInfo returns the Info of dense node i. If the DenseInfo array of a
// field has no entries, the field keeps its default value.
func (dic *denseInfoContext) decodeInfo(i int) (*Info, error) {
	if dic.absent {
		return &Info{Visible: true}, nil
	}

	if len(dic.versions) != 0 {
		dic.version = dic.versions[i] + dic.version
	}

	if len(dic.uids) != 0 {
		dic.uid = dic.uids[i] + dic.uid
	}

	if len(dic.timestamps) != 0 {
		dic.timestamp = dic.timestamps[i] + dic.timestamp
	}

	if len(dic.changesets) != 0 {
		dic.changeset = dic.changesets[i] + dic.changeset
	}

	if len(dic.userSids) != 0 {
		dic.userSid = dic.userSids[i] + dic.userSid
	}

	user, err := lookupString(dic.strings, int64(dic.userSid))
	if err != nil {
		return nil, err
	}

	info := &Info{
		Version:   dic.version,
		UID:       dic.uid,
		Timestamp: toTimestamp(dic.dateGranularity, int32(dic.timestamp)),
		Changeset: dic.changeset,
		User:      user,
	}

	if len(dic.versions) == 0 {
		info.Version = protobuf.Default_Info_Version
	}

	if dic.visibilities == nil {
		info.Visible = true
	} else {
		info.Visible = dic.visibilities[i]
	}

	return info, nil
}

type tagsContext struct {
	strings []string
	i       int
	keyVals []int32
}

func (c *blockContext) newTagsContext(keyVals []int32) *tagsContext {
	tc := &tagsContext{strings: c.strings}

	if len(keyVals) != 0 {
		tc.keyVals = keyVals
	}

	return tc
}

func (tic *tagsContext) decodeTags() (map[string]string, error) {
	if tic.keyVals == nil {
		return map[string]string{}, nil
	}

	tags := make(map[string]string)
	i := tic.i

	for tic.keyVals[i] > 0 {
		key, err := lookupString(tic.strings, int64(tic.keyVals[i]))
		if err != nil {
			return nil, err
		}

		val, err := lookupString(tic.strings, int64(tic.keyVals[i+1]))
		if err != nil {
			return nil, err
		}

		tags[key] = val
		i += 2
	}

	tic.i = i + 1

	return tags, nil
}

// decodeMemberType converts protobuf enum Relation_MemberType to a ElementType.
func decodeMemberType(mt protobuf.Relation_MemberType) ElementType {
	switch mt {
	case protobuf.Relation_NODE:
		return NODE
	case protobuf.Relation_WAY:
		return WAY
	case protobuf.Relation_RELATION:
		return RELATION
	default:
		panic("unrecognized member type")
	}
}

// toTimestamp converts a timestamp with a specific granularity, in units of
// milliseconds, to a UTC timestamp of type Time.
func toTimestamp(granularity int32, timestamp int32) time.Time {
	ms := time.Duration(timestamp*granularity) * time.Millisecond

	return time.Unix(0, ms.Nanoseconds()).UTC()
}
