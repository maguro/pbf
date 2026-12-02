// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

// Package edgecases holds the content of testdata/edge-cases.osm.pbf. Each
// case is one entity, with an ID and the encoder or decoder code path that it
// covers. The command in internal/tools/edgecases writes the file from these
// cases. TestEdgeCasesFixture decodes the file and compares each entity with
// its case.
//
// The cases cover what the OSM extracts in testdata do not have: extreme IDs
// and Info values, deltas that wrap, empty lists, and unusual strings.
//
// Each entity has a visible Info. The encoder writes no historical
// information (#24).
package edgecases

import (
	"fmt"
	"math"
	"time"

	"m4o.io/pbf/v2/internal/modeltest"
	"m4o.io/pbf/v2/model"
)

// Case is one entity in the fixture.
type Case struct {
	// ID identifies the case in test failures and in testdata/README.md.
	ID string
	// Covers names the code path that the case tests.
	Covers string
	// Entity is the value that the generator encodes.
	Entity model.Entity
}

const (
	utf8Text  = "Zoë 地図"
	roleOuter = "outer"
	keyCopy   = "copy"

	maxID = model.ID(math.MaxInt64)
	minID = model.ID(math.MinInt64)
)

// Header returns the header values that the generator writes. This is case
// H1: each header field that a caller can set has a value that is not the
// default, and the source is UTF-8. The encoder computes the bounding box
// from the nodes, so Header has no bounding box. The writing program and the
// required features are the encoder defaults. The optional features are not
// standard features, because the file has none of the properties that the
// standard features state.
func Header() model.Header {
	return model.Header{
		OptionalFeatures:                 []string{"edge-cases", "test-only"},
		Source:                           "edge cases, " + utf8Text,
		OsmosisReplicationTimestamp:      time.Date(2026, time.November, 3, 12, 34, 56, 0, time.UTC),
		OsmosisReplicationSequenceNumber: 4_321_987,
		OsmosisReplicationBaseURL:        "https://planet.example.org/replication/minute/",
	}
}

// Cases returns the cases in the order that the generator encodes them. The
// decoder returns the entities in this order.
//
//nolint:funlen // The function is a table of cases.
func Cases() []Case {
	epoch := time.Unix(0, 0).UTC()
	recent := time.Date(2026, time.November, 3, 12, 34, 56, 0, time.UTC)
	before1970 := time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC)

	zero := func() model.Info {
		return model.Info{Timestamp: epoch, Visible: true}
	}
	full := func() model.Info {
		return model.Info{
			Version:   1 << 30,
			UID:       math.MaxInt32,
			Timestamp: recent,
			Changeset: 1 << 40,
			User:      utf8Text,
			Visible:   true,
		}
	}
	negative := func() model.Info {
		return model.Info{Version: -1, UID: -1, Timestamp: before1970, Changeset: -1, User: "neg", Visible: true}
	}

	return []Case{
		{
			ID:     "N1",
			Covers: "Zero Info values. The empty user is string-table index 1, because index 0 is a dummy entry.",
			Entity: modeltest.WithInfo(&model.Node{ID: 1}, zero()),
		},
		{
			ID:     "N2",
			Covers: "Many tags in the dense keys_vals list, with UTF-8, spaces, = signs, and an empty value.",
			Entity: modeltest.WithInfo(&model.Node{ID: 2, Tags: manyTags(), Lat: 51.5074123, Lon: -0.1278456}, full()),
		},
		{
			ID: "N3",
			Covers: "A tag with an empty key. Index 0 ends the tags of a dense node, so the empty key must use " +
				"index 1. The next case has tags, so a wrong end of tags moves tags to the wrong node.",
			Entity: modeltest.WithInfo(&model.Node{ID: 3, Tags: model.Tags{{Key: "", Value: "x"}, {Key: "k", Value: "v"}}}, full()),
		},
		{
			ID:     "N4",
			Covers: "The maximum latitude and longitude.",
			Entity: modeltest.WithInfo(&model.Node{
				ID: 4, Tags: model.Tags{{Key: "corner", Value: "max"}},
				Lat: model.MaxLat, Lon: model.MaxLon,
			}, zero()),
		},
		{
			ID:     "N5",
			Covers: "The minimum latitude and longitude.",
			Entity: modeltest.WithInfo(&model.Node{ID: 5, Lat: model.MinLat, Lon: model.MinLon}, zero()),
		},
		{
			ID:     "N6a",
			Covers: "The minimum ID. The dense ID delta from the node before wraps.",
			Entity: modeltest.WithInfo(&model.Node{ID: minID, Lat: -33.8688197, Lon: 151.2092955}, full()),
		},
		{
			ID:     "N6b",
			Covers: "The maximum ID after the minimum ID. The dense ID delta of 2^64-1 wraps.",
			Entity: modeltest.WithInfo(&model.Node{ID: maxID, Lat: 35.6761919, Lon: 139.6503106}, full()),
		},
		{
			ID:     "N7a",
			Covers: "The maximum UID.",
			Entity: modeltest.WithInfo(&model.Node{ID: 7}, model.Info{UID: math.MaxInt32, Timestamp: recent, Visible: true}),
		},
		{
			ID:     "N7b",
			Covers: "The minimum UID after the maximum UID. The int32 dense UID delta wraps.",
			Entity: modeltest.WithInfo(&model.Node{ID: 8}, model.Info{UID: math.MinInt32, Timestamp: recent, Visible: true}),
		},
		{
			ID:     "N8",
			Covers: "Negative version, UID, and changeset, and a timestamp before 1970, in the dense Info columns.",
			Entity: modeltest.WithInfo(&model.Node{ID: 9}, negative()),
		},
		{
			ID:     "N9",
			Covers: "A long UTF-8 user name in the string table.",
			Entity: modeltest.WithInfo(&model.Node{ID: 10}, model.Info{User: longUser(), Timestamp: recent, Visible: true}),
		},

		{
			ID:     "W1",
			Covers: "A way without refs and without tags.",
			Entity: modeltest.WithInfo(&model.Way{ID: 1}, zero()),
		},
		{
			ID:     "W2",
			Covers: "A way with one ref and many tags.",
			Entity: modeltest.WithInfo(&model.Way{ID: 2, Tags: manyTags(), NodeIDs: []model.ID{1}}, full()),
		},
		{
			ID:     "W3",
			Covers: "A closed way with a repeated ref. The refs keep their order.",
			Entity: modeltest.WithInfo(&model.Way{ID: 3, NodeIDs: []model.ID{1, 2, 3, 4, 1}}, full()),
		},
		{
			ID:     "W4",
			Covers: "Refs of the minimum and maximum ID. The ref deltas wrap.",
			Entity: modeltest.WithInfo(&model.Way{ID: 4, NodeIDs: []model.ID{minID, maxID, minID}}, full()),
		},
		{
			ID:     "W5",
			Covers: "The minimum way ID, and refs to nodes that are not in the file.",
			Entity: modeltest.WithInfo(&model.Way{ID: minID, NodeIDs: []model.ID{100, 101}}, zero()),
		},
		{
			ID:     "W6",
			Covers: "Negative version, UID, and changeset, and a timestamp before 1970, in the Info of a way.",
			Entity: modeltest.WithInfo(&model.Way{ID: 6, NodeIDs: []model.ID{1, 2}}, negative()),
		},

		{
			ID:     "R1",
			Covers: "A relation without members.",
			Entity: modeltest.WithInfo(&model.Relation{ID: 1}, zero()),
		},
		{
			ID:     "R2",
			Covers: "Members of each type, an empty role, and a member that is the relation itself.",
			Entity: modeltest.WithInfo(&model.Relation{
				ID: 2, Tags: manyTags(),
				Members: []model.Member{
					{ID: 1, Type: model.NODE, Role: "stop"},
					{ID: 3, Type: model.WAY, Role: roleOuter},
					{ID: 1, Type: model.RELATION, Role: ""},
					{ID: 2, Type: model.RELATION, Role: "self"},
				},
			}, full()),
		},
		{
			ID:     "R3",
			Covers: "Member IDs of the minimum and maximum ID. The member ID deltas wrap. The role is UTF-8.",
			Entity: modeltest.WithInfo(&model.Relation{
				ID: 3,
				Members: []model.Member{
					{ID: minID, Type: model.NODE, Role: utf8Text},
					{ID: maxID, Type: model.WAY, Role: roleOuter},
					{ID: minID, Type: model.RELATION, Role: "inner"},
				},
			}, negative()),
		},
		{
			ID:     "R4",
			Covers: "The maximum relation ID, and a member that is not in the file.",
			Entity: modeltest.WithInfo(&model.Relation{
				ID:      maxID,
				Members: []model.Member{{ID: 999, Type: model.RELATION, Role: "parent"}},
			}, full()),
		},
		{
			ID:     "R5a",
			Covers: "The first of two relations with the same ID. Nothing checks for duplicate IDs.",
			Entity: modeltest.WithInfo(&model.Relation{ID: 5, Tags: model.Tags{{Key: keyCopy, Value: "1"}}}, zero()),
		},
		{
			ID:     "R5b",
			Covers: "The second of two relations with the same ID.",
			Entity: modeltest.WithInfo(&model.Relation{ID: 5, Tags: model.Tags{{Key: keyCopy, Value: "2"}}}, zero()),
		},

		{
			ID: "M1",
			Covers: "A node after the relations. The block holds a second dense group, and the dense ID " +
				"deltas of that group start from zero again.",
			Entity: modeltest.WithInfo(&model.Node{ID: 11, Tags: model.Tags{{Key: "after", Value: "relations"}}}, full()),
		},
	}
}

func manyTags() model.Tags {
	tags := model.Tags{
		{Key: "empty", Value: ""},
	}

	for i := range 36 {
		key := fmt.Sprintf("key%02d", i)
		value := fmt.Sprintf("value%02d", i)
		tags = append(tags, model.Tag{Key: key, Value: value})
	}

	tags = append(tags,
		model.Tag{Key: "name", Value: utf8Text},
		model.Tag{Key: "name:en", Value: "Map"},
		model.Tag{Key: "note", Value: "a value with spaces, commas, and = signs"},
	)

	return tags
}

func longUser() string {
	user := ""
	for range 64 {
		user += "地図"
	}

	return user
}
