// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package encoder

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"

	"github.com/destel/rill"
	"golang.org/x/exp/constraints"
	"google.golang.org/protobuf/proto"

	"m4o.io/pbf/v2/internal/pb"
	"m4o.io/pbf/v2/model"
)

// The encoder writes DateGranularityMs, Granularity, LatOffset, and LonOffset
// in each primitive block. Granularity, LatOffset, and LonOffset are in
// nanodegrees. DateGranularityMs is in
// milliseconds.
const (
	DateGranularityMs = 1000
	Granularity       = 100
	LatOffset         = 0
	LonOffset         = 0

	// EntityLimit is the max number of entities in a pb.PrimitiveBlock.
	// Certain programs (e.g. osmosis 0.38) limit the number of entities in
	// each block to 8000 when writing PBF format.
	EntityLimit = 8000
)

// SaveBlock writes the blob in bb to w as an OSMData blob, with a blob header.
// If bb holds an error, SaveBlock writes nothing and returns that error.
func SaveBlock(w io.Writer, bb rill.Try[[]byte]) error {
	if bb.Error != nil {
		return bb.Error
	}

	hdr := &pb.BlobHeader{
		Type:     proto.String("OSMData"),
		Datasize: proto.Int32(int32(len(bb.Value))), //nolint:gosec // The encoder does not check the 32 MiB blob limit. See maguro/pbf#11.
	}

	hb, err := proto.Marshal(hdr)
	if err != nil {
		return fmt.Errorf("could not marshal blob header: %w", err)
	}

	//nolint:gosec // A BlobHeader is much smaller than the 64 KiB limit.
	if err = binary.Write(w, binary.BigEndian, uint32(len(hb))); err != nil {
		return fmt.Errorf("could not write header size: %w", err)
	}

	if _, err = w.Write(hb); err != nil {
		return fmt.Errorf("could not write blob header: %w", err)
	}

	if _, err = w.Write(bb.Value); err != nil {
		return fmt.Errorf("could not write blob data: %w", err)
	}

	return nil
}

type blockContext struct {
	table    *Table
	bbox     model.BoundingBox
	entities []model.Entity
}

func newBlockContext(entities []model.Entity) *blockContext {
	strings := NewStrings()

	for _, e := range entities {
		extractTagsAndInfo(strings, e)

		if r, ok := e.(*model.Relation); ok {
			extractMemberRoles(strings, r)
		}
	}

	return &blockContext{
		table:    strings.CalcTable(),
		entities: entities,
	}
}

// extractPrimitiveBlock returns a block with one primitive group for each run
// of entities that sameGroup accepts. The groups keep the order of the
// entities.
func (bc *blockContext) extractPrimitiveBlock() *pb.PrimitiveBlock {
	var groups []*pb.PrimitiveGroup

	for start := 0; start < len(bc.entities); {
		end := start + 1
		for end < len(bc.entities) && sameGroup(bc.entities[start], bc.entities[end]) {
			end++
		}

		groups = append(groups, bc.extractPrimitiveGroup(bc.entities[start:end]))
		start = end
	}

	b := &pb.PrimitiveBlock{
		Stringtable: &pb.StringTable{
			S: bc.table.AsArray(),
		},
		Primitivegroup:  groups,
		Granularity:     proto.Int32(Granularity),
		LatOffset:       proto.Int64(LatOffset),
		LonOffset:       proto.Int64(LonOffset),
		DateGranularity: proto.Int32(DateGranularityMs),
	}

	return b
}

// extractPrimitiveGroup returns a group that holds run. sameGroup accepts all
// entities in run.
func (bc *blockContext) extractPrimitiveGroup(run []model.Entity) *pb.PrimitiveGroup {
	switch run[0].(type) {
	case *model.Node:
		return &pb.PrimitiveGroup{Dense: bc.extractDenseNodes(run)}
	case *model.Way:
		return &pb.PrimitiveGroup{Ways: bc.extractWays(run)}
	case *model.Relation:
		return &pb.PrimitiveGroup{Relations: bc.extractRelations(run)}
	default:
		panic("unknown type")
	}
}

// extractDenseNodes returns the nodes of run. All nodes in run have an Info, or
// all nodes in run have no Info. If they have no Info, the result has no
// DenseInfo.
func (bc *blockContext) extractDenseNodes(run []model.Entity) *pb.DenseNodes {
	dn := &pb.DenseNodes{}

	_, hasInfo := run[0].GetInfo()

	ids := make([]int64, 0)

	lats := make([]int64, 0)
	lons := make([]int64, 0)

	versions := make([]int32, 0)
	uids := make([]int32, 0)
	ts := make([]int64, 0)
	cs := make([]int64, 0)
	usids := make([]int32, 0)

	keyValIDs := make([]int32, 0)

	for _, e := range run {
		n := e.(*model.Node) //nolint:forcetypeassert // All entities in run are nodes.

		ids = append(ids, int64(n.ID))

		lat := n.Lat
		lon := n.Lon

		bc.bbox.ExpandWithLatLng(lat, lon)

		lats = append(lats, model.ToCoordinate(LatOffset, Granularity, lat))
		lons = append(lons, model.ToCoordinate(LonOffset, Granularity, lon))

		if info, ok := n.GetInfo(); ok {
			versions = append(versions, info.Version)
			uids = append(uids, int32(info.UID))
			ts = append(ts, fromTimestamp(DateGranularityMs, info.Timestamp))
			cs = append(cs, info.Changeset)
			usids = append(usids, bc.table.IndexOf(info.User))
		}

		kIDs, vIDs := calcTagIDs(n.Tags, bc.table)
		for i, k := range kIDs {
			keyValIDs = append(keyValIDs, int32(k), int32(vIDs[i])) //nolint:gosec // The values are table indexes that IndexOf returned as int32.
		}

		keyValIDs = append(keyValIDs, 0)
	}

	dn.Id = calcDeltas(ids)

	if hasInfo {
		dn.Denseinfo = &pb.DenseInfo{
			Version:   versions,
			Timestamp: calcDeltas(ts),
			Changeset: calcDeltas(cs),
			Uid:       calcDeltas(uids),
			UserSid:   calcDeltas(usids),
		}
	}

	dn.Lat = calcDeltas(lats)
	dn.Lon = calcDeltas(lons)
	dn.KeysVals = keyValIDs

	return dn
}

func (bc *blockContext) extractWays(run []model.Entity) []*pb.Way {
	var ways []*pb.Way

	for _, e := range run {
		w := e.(*model.Way) //nolint:forcetypeassert // All entities in run are ways.

		var refs []int64

		for _, r := range w.NodeIDs {
			refs = append(refs, int64(r))
		}

		keyIDs, valIDs := calcTagIDs(w.Tags, bc.table)

		way := &pb.Way{
			Id:   proto.Int64(int64(w.ID)),
			Keys: keyIDs,
			Vals: valIDs,
			Refs: calcDeltas(refs),
		}

		if info, ok := w.GetInfo(); ok {
			way.Info = toInfoPb(info, bc.table)
		}

		ways = append(ways, way)
	}

	return ways
}

func (bc *blockContext) extractRelations(run []model.Entity) []*pb.Relation {
	var relations []*pb.Relation

	for _, e := range run {
		r := e.(*model.Relation) //nolint:forcetypeassert // All entities in run are relations.

		keyIDs, valIDs := calcTagIDs(r.Tags, bc.table)
		memids := make([]int64, len(r.Members))
		roleids := make([]int32, len(r.Members))
		types := make([]pb.Relation_MemberType, len(r.Members))

		for i, m := range r.Members {
			memids[i] = int64(m.ID)
			roleids[i] = bc.table.IndexOf(m.Role)
			types[i] = pb.Relation_MemberType(m.Type)
		}

		relation := &pb.Relation{
			Id:       proto.Int64(int64(r.ID)),
			Keys:     keyIDs,
			Vals:     valIDs,
			RolesSid: roleids,
			Memids:   calcDeltas(memids),
			Types:    types,
		}

		if info, ok := r.GetInfo(); ok {
			relation.Info = toInfoPb(info, bc.table)
		}

		relations = append(relations, relation)
	}

	return relations
}

func extractMemberRoles(strings *Strings, r *model.Relation) {
	for _, m := range r.Members {
		strings.Add(m.Role)
	}
}

func extractTagsAndInfo(strings *Strings, e model.Entity) {
	for _, t := range e.GetTags() {
		strings.Add(t.Key)
		strings.Add(t.Value)
	}

	if info, ok := e.GetInfo(); ok {
		strings.Add(info.User)
	}
}

func entityType(e model.Entity) model.EntityType {
	switch e.(type) {
	case *model.Way:
		return model.WAY
	case *model.Relation:
		return model.RELATION
	default:
		return model.NODE
	}
}

// sameGroup reports whether one primitive group can hold a and b. The entities
// must have the same type. A DenseInfo applies to all nodes of its group, so two
// nodes must also both have an Info or both have no Info.
func sameGroup(a, b model.Entity) bool {
	aType := entityType(a)
	if aType != entityType(b) {
		return false
	}

	if aType != model.NODE {
		return true
	}

	_, aHasInfo := a.GetInfo()
	_, bHasInfo := b.GetInfo()

	return aHasInfo == bHasInfo
}

// calcDeltas calculates the delta-encoding of the values.
func calcDeltas[T interface {
	constraints.Integer | constraints.Float
}](values []T) []T {
	prev := T(0)
	deltas := make([]T, len(values))

	for i, id := range values {
		deltas[i] = id - prev
		prev = id
	}

	return deltas
}

func calcTagIDs(tags model.Tags, table *Table) (keyIDs, valIDs []uint32) {
	if len(tags) == 0 {
		return nil, nil
	}

	keyIDs = make([]uint32, len(tags))
	valIDs = make([]uint32, len(tags))

	for i, t := range tags {
		keyIDs[i] = uint32(table.IndexOf(t.Key))   //nolint:gosec // IndexOf returns an index that is not negative.
		valIDs[i] = uint32(table.IndexOf(t.Value)) //nolint:gosec // IndexOf returns an index that is not negative.
	}

	return keyIDs, valIDs
}

func toInfoPb(info model.Info, table *Table) *pb.Info {
	pbInfo := &pb.Info{
		Version:   proto.Int32(info.Version),
		Timestamp: proto.Int64(fromTimestamp(DateGranularityMs, info.Timestamp)),
		Changeset: proto.Int64(info.Changeset),
		Uid:       proto.Int32(int32(info.UID)),
		UserSid:   proto.Uint32(uint32(table.IndexOf(info.User))), //nolint:gosec // IndexOf returns an index that is not negative.
	}

	return pbInfo
}

// fromTimestamp converts a timestamp with a specific granularity, in units of
// milliseconds, to a UTC timestamp of type Time.
//
//nolint:unparam // The PBF format lets each block set its date_granularity. The encoder writes only DateGranularityMs.
func fromTimestamp(granularity int32, timestamp time.Time) int64 {
	millis := timestamp.UnixMilli()

	return millis / int64(granularity)
}
