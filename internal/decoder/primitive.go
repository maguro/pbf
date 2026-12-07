// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"m4o.io/pbf/v2/internal/pb"
	"m4o.io/pbf/v2/model"
)

// errStringIndex is the error for a string index outside the string table.
var errStringIndex = errors.New("string table index out of range")

// errDenseInfoLength tells that an array of a DenseInfo has entries, but not
// one entry for each dense node.
var errDenseInfoLength = errors.New("dense info array length does not match node count")

// scratchPool holds idle scratch values.
var scratchPool = sync.Pool{
	New: func() any { return new(scratch) },
}

// parsePrimitiveBlock decodes the entities of one encoded PrimitiveBlock. It
// returns an error for each block that proto.Unmarshal rejects. If the decode
// panics, parsePrimitiveBlock returns the error of validatePrimitiveBlock for
// buf. If validatePrimitiveBlock returns nil, parsePrimitiveBlock panics again.
func parsePrimitiveBlock(buf []byte) (entities []model.Entity, err error) {
	defer func() {
		if r := recover(); r != nil {
			verr := validatePrimitiveBlock(buf)
			if verr == nil {
				panic(r)
			}

			entities, err = nil, fmt.Errorf("unable to unmarshal primitive block: %w", verr)
		}
	}()

	entities, err = decodePrimitiveBlock(buf)
	if err != nil {
		return nil, fmt.Errorf("unable to unmarshal primitive block: %w", err)
	}

	return entities, nil
}

// decodePrimitiveBlock decodes the entities of one encoded PrimitiveBlock. It
// returns an error for each block that proto.Unmarshal rejects.
func decodePrimitiveBlock(buf []byte) ([]model.Entity, error) {
	s := scratchPool.Get().(*scratch) //nolint:forcetypeassert // The pool holds only scratch values.
	defer s.release()

	c, groups, err := s.decodeBlockFields(buf)
	if err != nil {
		return nil, err
	}

	entities := make([]model.Entity, 0)
	for _, group := range groups {
		entities, err = c.decodeGroup(s, entities, group)
		if err != nil {
			return nil, err
		}
	}

	return entities, nil
}

// scratch holds the buffers that parsePrimitiveBlock fills while it reads one
// block. No entity refers to the memory of a scratch value.
type scratch struct {
	strings []string

	// These buffers hold the fields of the dense nodes of one group.
	ids        []int64
	lats       []int64
	lons       []int64
	keysVals   []int32
	versions   []int32
	timestamps []int64
	changesets []int64
	uids       []model.UID
	userSids   []int32
	visibles   []bool

	// hasDenseInfo is true if the DenseNodes has a denseinfo field.
	hasDenseInfo bool

	// These buffers hold the fields of one node, way, or relation.
	keys     []uint32
	vals     []uint32
	info     info
	refs     []int64
	rolesSid []int32
	memids   []int64
	types    []int32

	// These buffers hold the encoded ways and relations of one group.
	ways      [][]byte
	relations [][]byte
}

// release clears the strings and the encoded messages that s refers to. Then
// release puts s back in the pool.
func (s *scratch) release() {
	clear(s.strings[:cap(s.strings)])
	clear(s.ways[:cap(s.ways)])
	clear(s.relations[:cap(s.relations)])

	scratchPool.Put(s)
}

// decodeBlockFields reads the string table and the scalar fields of a
// PrimitiveBlock. It returns them with the encoded primitive groups of the
// block.
func (s *scratch) decodeBlockFields(b []byte) (*blockContext, [][]byte, error) {
	c := &blockContext{granularity: defaultGranularity, dateGranularity: defaultDateGranularity}

	var (
		groups   [][]byte
		hasTable bool
	)

	s.strings = s.strings[:0]

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return nil, nil, err
		}

		switch {
		case f.typ == protowire.VarintType:
			c.setScalar(f)
		case f.typ == protowire.BytesType && f.num == blockStringTable:
			err = s.appendStrings(f.bytes)
			hasTable = true
		case f.typ == protowire.BytesType && f.num == blockGroup:
			groups = append(groups, f.bytes)
		}

		if err != nil {
			return nil, nil, err
		}
	}

	if !hasTable {
		return nil, nil, fmt.Errorf("%s: %w", primitiveBlockSpec.name, errRequiredField)
	}

	c.strings = s.strings

	return c, groups, nil
}

// appendStrings appends the strings of a StringTable to s.strings.
func (s *scratch) appendStrings(b []byte) error {
	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return err
		}

		if f.num == stringTableS && f.typ == protowire.BytesType {
			s.strings = append(s.strings, string(f.bytes))
		}
	}

	return nil
}

// resetEntity empties the fields of one node, way, or relation in s.
func (s *scratch) resetEntity() {
	s.keys = s.keys[:0]
	s.vals = s.vals[:0]
	s.info = info{}
}

// decodeEntityField reads f into s if f is the keys, the vals, or the info
// field of a node, a way, or a relation. Otherwise it does nothing.
func (s *scratch) decodeEntityField(f wireField) error {
	var err error

	switch {
	case f.num == entityKeys && isVarints(f.typ):
		s.keys, err = appendUint32s(s.keys, f)
	case f.num == entityVals && isVarints(f.typ):
		s.vals, err = appendUint32s(s.vals, f)
	case f.num == entityInfo && f.typ == protowire.BytesType:
		err = s.info.merge(f.bytes)
	}

	return err
}

// decodeRelationField reads f into s if f is a field of a relation other than
// its id. Otherwise it does nothing.
func (s *scratch) decodeRelationField(f wireField) error {
	var err error

	switch {
	case f.num == relationRolesSid && isVarints(f.typ):
		s.rolesSid, err = appendInt32s(s.rolesSid, f)
	case f.num == relationMemids && isVarints(f.typ):
		s.memids, err = appendSint64s(s.memids, f)
	case f.num == relationTypes && isVarints(f.typ):
		s.types, err = appendInt32s(s.types, f)
	default:
		err = s.decodeEntityField(f)
	}

	return err
}

// resetDense empties the dense node fields of s.
func (s *scratch) resetDense() {
	s.ids = s.ids[:0]
	s.lats = s.lats[:0]
	s.lons = s.lons[:0]
	s.keysVals = s.keysVals[:0]
	s.versions = s.versions[:0]
	s.timestamps = s.timestamps[:0]
	s.changesets = s.changesets[:0]
	s.uids = s.uids[:0]
	s.userSids = s.userSids[:0]
	s.visibles = s.visibles[:0]
	s.hasDenseInfo = false
}

// appendDenseNodes appends the fields of a DenseNodes to the dense node fields
// of s.
func (s *scratch) appendDenseNodes(b []byte) error {
	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return err
		}

		switch {
		case f.num == denseID && isVarints(f.typ):
			s.ids, err = appendSint64s(s.ids, f)
		case f.num == denseInfo && f.typ == protowire.BytesType:
			s.hasDenseInfo = true
			err = s.appendDenseInfo(f.bytes)
		case f.num == denseLat && isVarints(f.typ):
			s.lats, err = appendSint64s(s.lats, f)
		case f.num == denseLon && isVarints(f.typ):
			s.lons, err = appendSint64s(s.lons, f)
		case f.num == denseKeysVals && isVarints(f.typ):
			s.keysVals, err = appendInt32s(s.keysVals, f)
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// appendDenseInfo appends the fields of a DenseInfo to the dense node fields of
// s.
func (s *scratch) appendDenseInfo(b []byte) error {
	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return err
		}

		if !isVarints(f.typ) {
			continue
		}

		switch f.num {
		case infoVersion:
			s.versions, err = appendInt32s(s.versions, f)
		case infoTimestamp:
			s.timestamps, err = appendSint64s(s.timestamps, f)
		case infoChangeset:
			s.changesets, err = appendSint64s(s.changesets, f)
		case infoUID:
			s.uids, err = appendUIDs(s.uids, f)
		case infoUserSid:
			s.userSids, err = appendSint32s(s.userSids, f)
		case infoVisible:
			s.visibles, err = appendBools(s.visibles, f)
		default:
			// The field is not a field of DenseInfo.
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// info holds the fields of one Info message.
type info struct {
	present    bool
	version    int32
	timestamp  int64
	changeset  int64
	uid        int32
	userSid    uint32
	visible    bool
	hasVisible bool
}

// merge reads the fields of an Info into i. A field that b holds replaces the
// value that i holds.
func (i *info) merge(b []byte) error {
	if !i.present {
		*i = info{present: true, version: defaultVersion}
	}

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return err
		}

		if f.typ != protowire.VarintType {
			continue
		}

		switch f.num {
		case infoVersion:
			i.version = int32(f.varint) //nolint:gosec // An int32 field keeps the low 32 bits.
		case infoTimestamp:
			i.timestamp = int64(f.varint) //nolint:gosec // An int64 field keeps all 64 bits.
		case infoChangeset:
			i.changeset = int64(f.varint) //nolint:gosec // An int64 field keeps all 64 bits.
		case infoUID:
			i.uid = int32(f.varint) //nolint:gosec // An int32 field keeps the low 32 bits.
		case infoUserSid:
			i.userSid = uint32(f.varint) //nolint:gosec // A uint32 field keeps the low 32 bits.
		case infoVisible:
			i.visible = protowire.DecodeBool(f.varint)
			i.hasVisible = true
		default:
			// The field is not a field of Info.
		}
	}

	return nil
}

type blockContext struct {
	strings         []string
	granularity     int32
	latOffset       int64
	lonOffset       int64
	dateGranularity int32
}

// setScalar reads the varint field f of a PrimitiveBlock into c.
func (c *blockContext) setScalar(f wireField) {
	switch f.num {
	case blockGranularity:
		c.granularity = int32(f.varint) //nolint:gosec // An int32 field keeps the low 32 bits.
	case blockDateGranularity:
		c.dateGranularity = int32(f.varint) //nolint:gosec // An int32 field keeps the low 32 bits.
	case blockLatOffset:
		c.latOffset = int64(f.varint) //nolint:gosec // An int64 field keeps all 64 bits.
	case blockLonOffset:
		c.lonOffset = int64(f.varint) //nolint:gosec // An int64 field keeps all 64 bits.
	default:
		// The field is not a scalar field of PrimitiveBlock.
	}
}

// decodeGroup appends the entities of a PrimitiveGroup to entities. The nodes
// come first, then the dense nodes, then the ways, then the relations.
func (c *blockContext) decodeGroup(s *scratch, entities []model.Entity, b []byte) ([]model.Entity, error) {
	s.resetDense()
	s.ways = s.ways[:0]
	s.relations = s.relations[:0]

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return nil, err
		}

		if f.typ != protowire.BytesType {
			continue
		}

		switch f.num {
		case groupNodes:
			var node *model.Node

			node, err = c.decodeNode(s, f.bytes)
			entities = append(entities, node)
		case groupDense:
			err = s.appendDenseNodes(f.bytes)
		case groupWays:
			s.ways = append(s.ways, f.bytes)
		case groupRelations:
			s.relations = append(s.relations, f.bytes)
		case groupChangeSets:
			err = validateMessage(&changeSetSpec, f.bytes)
		default:
			// The field is not a field of PrimitiveGroup.
		}

		if err != nil {
			return nil, err
		}
	}

	entities, err := c.decodeDenseNodes(s, entities)
	if err != nil {
		return nil, err
	}

	return c.decodeWaysAndRelations(s, entities)
}

// decodeWaysAndRelations appends the ways and the relations of s to entities.
func (c *blockContext) decodeWaysAndRelations(s *scratch, entities []model.Entity) ([]model.Entity, error) {
	for _, b := range s.ways {
		way, err := c.decodeWay(s, b)
		if err != nil {
			return nil, err
		}

		entities = append(entities, way)
	}

	for _, b := range s.relations {
		relation, err := c.decodeRelation(s, b)
		if err != nil {
			return nil, err
		}

		entities = append(entities, relation)
	}

	return entities, nil
}

// decodeNode decodes a Node.
func (c *blockContext) decodeNode(s *scratch, b []byte) (*model.Node, error) {
	const required = 1<<entityID | 1<<nodeLat | 1<<nodeLon

	var (
		id, lat, lon int64
		seen         uint32
	)

	s.resetEntity()

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return nil, err
		}

		switch {
		case f.typ == protowire.VarintType && f.num == entityID:
			id = protowire.DecodeZigZag(f.varint)
			seen |= 1 << entityID
		case f.typ == protowire.VarintType && f.num == nodeLat:
			lat = protowire.DecodeZigZag(f.varint)
			seen |= 1 << nodeLat
		case f.typ == protowire.VarintType && f.num == nodeLon:
			lon = protowire.DecodeZigZag(f.varint)
			seen |= 1 << nodeLon
		default:
			err = s.decodeEntityField(f)
		}

		if err != nil {
			return nil, err
		}
	}

	if seen != required {
		return nil, fmt.Errorf("%s: %w", nodeSpec.name, errRequiredField)
	}

	tags, err := c.decodeTags(s.keys, s.vals)
	if err != nil {
		return nil, err
	}

	n := &model.Node{
		ID:   model.ID(id),
		Tags: tags,
		Lat:  model.ToDegrees(c.latOffset, c.granularity, lat),
		Lon:  model.ToDegrees(c.lonOffset, c.granularity, lon),
	}
	if err := c.setInfo(n, &s.info); err != nil {
		return nil, err
	}

	return n, nil
}

// decodeDenseNodes appends the dense nodes that the dense node fields of s
// hold to entities.
func (c *blockContext) decodeDenseNodes(s *scratch, entities []model.Entity) ([]model.Entity, error) {
	entities = slices.Grow(entities, len(s.ids))

	tic := c.newTagsContext(s.keysVals)

	dic, err := c.newDenseInfoContext(s)
	if err != nil {
		return nil, err
	}

	var id, lat, lon int64
	for i := range s.ids {
		id += s.ids[i]
		lat += s.lats[i]
		lon += s.lons[i]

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

// decodeWay decodes a Way.
func (c *blockContext) decodeWay(s *scratch, b []byte) (*model.Way, error) {
	var (
		id    int64
		hasID bool
	)

	s.resetEntity()
	s.refs = s.refs[:0]

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return nil, err
		}

		switch {
		case f.typ == protowire.VarintType && f.num == entityID:
			id, hasID = int64(f.varint), true //nolint:gosec // An int64 field keeps all 64 bits.
		case f.num == wayRefs && isVarints(f.typ):
			s.refs, err = appendSint64s(s.refs, f)
		case f.typ == protowire.BytesType && (f.num == wayLat || f.num == wayLon):
			if !validVarints(f.bytes) {
				err = errPackedField
			}
		default:
			err = s.decodeEntityField(f)
		}

		if err != nil {
			return nil, err
		}
	}

	if !hasID {
		return nil, fmt.Errorf("%s: %w", waySpec.name, errRequiredField)
	}

	nodeIDs := decodeNodeIDs(s.refs)

	tags, err := c.decodeTags(s.keys, s.vals)
	if err != nil {
		return nil, err
	}

	w := &model.Way{
		ID:      model.ID(id),
		Tags:    tags,
		NodeIDs: nodeIDs,
	}
	if err := c.setInfo(w, &s.info); err != nil {
		return nil, err
	}

	return w, nil
}

// decodeRelation decodes a Relation.
func (c *blockContext) decodeRelation(s *scratch, b []byte) (*model.Relation, error) {
	var (
		id    int64
		hasID bool
	)

	s.resetEntity()
	s.rolesSid = s.rolesSid[:0]
	s.memids = s.memids[:0]
	s.types = s.types[:0]

	for len(b) > 0 {
		var (
			f   wireField
			err error
		)

		f, b, err = consumeField(b)
		if err != nil {
			return nil, err
		}

		switch {
		case f.typ == protowire.VarintType && f.num == entityID:
			id, hasID = int64(f.varint), true //nolint:gosec // An int64 field keeps all 64 bits.
		default:
			err = s.decodeRelationField(f)
		}

		if err != nil {
			return nil, err
		}
	}

	if !hasID {
		return nil, fmt.Errorf("%s: %w", relationSpec.name, errRequiredField)
	}

	tags, err := c.decodeTags(s.keys, s.vals)
	if err != nil {
		return nil, err
	}

	members, err := c.decodeMembers(s)
	if err != nil {
		return nil, err
	}

	r := &model.Relation{
		ID:      model.ID(id),
		Tags:    tags,
		Members: members,
	}
	if err := c.setInfo(r, &s.info); err != nil {
		return nil, err
	}

	return r, nil
}

// decodeMembers decodes the members of the relation that the relation fields
// of s hold.
func (c *blockContext) decodeMembers(s *scratch) ([]model.Member, error) {
	members := make([]model.Member, len(s.memids))

	var memid int64

	for i := range s.memids {
		memid = s.memids[i] + memid

		role, err := stringAt(c.strings, s.rolesSid[i])
		if err != nil {
			return nil, err
		}

		members[i] = model.Member{
			ID:   model.ID(memid),
			Type: decodeMemberType(pb.Relation_MemberType(s.types[i])),
			Role: role,
		}
	}

	return members, nil
}

// setInfo sets the Info of e from src. It does nothing if src is not present.
func (c *blockContext) setInfo(e interface{ SetInfo(info model.Info) }, src *info) error {
	if !src.present {
		return nil
	}

	i, err := c.decodeInfo(src)
	if err != nil {
		return err
	}

	e.SetInfo(i)

	return nil
}

func (c *blockContext) decodeTags(keyIDs, valIDs []uint32) (model.Tags, error) {
	if len(keyIDs) == 0 {
		return nil, nil
	}

	tags := make(model.Tags, len(keyIDs))
	for i, keyID := range keyIDs {
		key, err := stringAt(c.strings, keyID)
		if err != nil {
			return nil, err
		}

		val, err := stringAt(c.strings, valIDs[i])
		if err != nil {
			return nil, err
		}

		tags[i] = model.Tag{Key: key, Value: val}
	}

	return tags, nil
}

func (c *blockContext) decodeInfo(src *info) (model.Info, error) {
	user, err := stringAt(c.strings, src.userSid)
	if err != nil {
		return model.Info{}, err
	}

	i := model.Info{
		Version:   src.version,
		UID:       model.UID(src.uid),
		Timestamp: toTimestamp(c.dateGranularity, src.timestamp),
		Changeset: src.changeset,
		User:      user,
		Visible:   true,
	}

	if src.hasVisible {
		i.Visible = src.visible
	}

	return i, nil
}

// newDenseInfoContext returns nil if the dense nodes of s have no DenseInfo. It
// returns an error that wraps errDenseInfoLength if an array of the DenseInfo
// has entries, but not one entry for each dense node.
func (c *blockContext) newDenseInfoContext(s *scratch) (*denseInfoContext, error) {
	if !s.hasDenseInfo {
		return nil, nil
	}

	n := len(s.ids)
	for _, l := range []int{
		len(s.versions), len(s.uids), len(s.timestamps), len(s.changesets), len(s.userSids), len(s.visibles),
	} {
		if l != 0 && l != n {
			return nil, fmt.Errorf("%w: %d entries for %d nodes", errDenseInfoLength, l, n)
		}
	}

	dic := &denseInfoContext{
		dateGranularity: c.dateGranularity,
		strings:         c.strings,
		versions:        s.versions,
		uids:            s.uids,
		timestamps:      s.timestamps,
		changesets:      s.changesets,
		userSids:        s.userSids,
	}

	if len(s.visibles) != 0 {
		dic.visibilities = s.visibles
	}

	return dic, nil
}

func (c *blockContext) newTagsContext(keyVals []int32) *tagsContext {
	tc := &tagsContext{strings: c.strings}

	if len(keyVals) != 0 {
		tc.keyVals = keyVals
	}

	return tc
}

type denseInfoContext struct {
	version   int32
	timestamp int64
	changeset int64
	uid       model.UID
	userSid   int32

	dateGranularity int32
	strings         []string
	versions        []int32
	uids            []model.UID
	timestamps      []int64
	changesets      []int64
	userSids        []int32
	visibilities    []bool
}

// decodeInfo returns the Info of dense node i. If the DenseInfo array of a
// field has no entries, the field keeps its default value.
func (dic *denseInfoContext) decodeInfo(i int) (model.Info, error) {
	if len(dic.versions) != 0 {
		dic.version += dic.versions[i]
	}

	if len(dic.uids) != 0 {
		dic.uid += dic.uids[i]
	}

	if len(dic.timestamps) != 0 {
		dic.timestamp += dic.timestamps[i]
	}

	if len(dic.changesets) != 0 {
		dic.changeset += dic.changesets[i]
	}

	if len(dic.userSids) != 0 {
		dic.userSid += dic.userSids[i]
	}

	user, err := stringAt(dic.strings, dic.userSid)
	if err != nil {
		return model.Info{}, err
	}

	info := model.Info{
		Version:   dic.version,
		UID:       dic.uid,
		Timestamp: toTimestamp(dic.dateGranularity, dic.timestamp),
		Changeset: dic.changeset,
		User:      user,
	}

	if len(dic.versions) == 0 {
		info.Version = defaultVersion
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

func (tic *tagsContext) decodeTags() (model.Tags, error) {
	if tic.keyVals == nil {
		return nil, nil
	}

	start := tic.i

	end, n := start, 0
	for tic.keyVals[end] > 0 {
		end += 2
		n++
	}

	tic.i = end + 1

	if n == 0 {
		return nil, nil
	}

	tags := make(model.Tags, 0, n)
	for i := start; i < end; i += 2 {
		key, err := stringAt(tic.strings, tic.keyVals[i])
		if err != nil {
			return nil, err
		}

		val, err := stringAt(tic.strings, tic.keyVals[i+1])
		if err != nil {
			return nil, err
		}

		tags = append(tags, model.Tag{Key: key, Value: val})
	}

	return tags, nil
}

// decodeNodeIDs returns the node ids that the delta coded refs hold.
func decodeNodeIDs(refs []int64) []model.ID {
	nodeIDs := make([]model.ID, len(refs))

	var nodeID int64

	for i, delta := range refs {
		nodeID = delta + nodeID
		nodeIDs[i] = model.ID(nodeID)
	}

	return nodeIDs
}

// decodeMemberType converts protobuf enum Relation_MemberType to a EntityType.
func decodeMemberType(mt pb.Relation_MemberType) model.EntityType {
	switch mt {
	case pb.Relation_NODE:
		return model.NODE
	case pb.Relation_WAY:
		return model.WAY
	case pb.Relation_RELATION:
		return model.RELATION
	default:
		panic("unrecognized member type")
	}
}

// toTimestamp converts a timestamp with a specific granularity, in units of
// milliseconds, to a UTC timestamp of type Time.
func toTimestamp(granularity int32, timestamp int64) time.Time {
	return time.UnixMilli(timestamp * int64(granularity)).UTC()
}

// stringAt returns the string of table at index. It returns errStringIndex if
// index is outside table.
func stringAt[T int32 | uint32](table []string, index T) (string, error) {
	i := int64(index)
	if i < 0 || i >= int64(len(table)) {
		return "", fmt.Errorf("%w: %d", errStringIndex, i)
	}

	return table[i], nil
}
