// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

// Package model contains the shared model for OpenStreetMap PBF encoders/decoders.
package model

//go:generate stringer -type=EntityType

import (
	"time"
)

// UID is the primary key for a user.
type UID int32

// Info represents information common to Node, Way, and Relation entities.
type Info struct {
	Version   int32
	UID       UID
	Timestamp time.Time
	Changeset int64
	User      string
	// Visible is false for a deleted version in a history file. The encoder
	// does not write the visible flag. Thus each entity in a file that the
	// encoder writes decodes with Visible set to true.
	Visible bool
}

// Entity is a Node, a Way, or a Relation. A type outside package model cannot implement it.
type Entity interface {
	isEntity() // prevents extensions

	// GetID returns the ID of the entity.
	GetID() ID

	// GetTags returns the Tags of the entity. The returned slice is the
	// slice of the entity, not a copy. It is nil if the entity has no tags.
	GetTags() Tags

	// GetInfo returns the Info of the entity and true. If the entity has no
	// Info, GetInfo returns the zero Info and false.
	GetInfo() (Info, bool)
}

// ID is the primary key of an entity.
type ID int64

// Node represents a specific point on the earth's surface defined by its
// latitude and longitude. Each node comprises at least an id number and a
// pair of coordinates.
type Node struct {
	ID      ID
	Tags    Tags
	info    Info
	hasInfo bool
	Lat     Degrees
	Lon     Degrees
}

var _ Entity = (*Node)(nil)

// GetID returns the ID of the node. It implements Entity.
func (r *Node) GetID() ID {
	return r.ID
}

// GetTags returns the Tags of the node. It implements Entity.
func (r *Node) GetTags() Tags {
	return r.Tags
}

// GetInfo returns the Info of the node and true. If the node has no Info,
// GetInfo returns the zero Info and false. It implements Entity.
func (r *Node) GetInfo() (Info, bool) {
	return r.info, r.hasInfo
}

// SetInfo sets the Info of the node. After the call, GetInfo returns info and
// true.
func (r *Node) SetInfo(info Info) {
	r.info = info
	r.hasInfo = true
}

func (r *Node) isEntity() {}

// Way is an ordered list of between 2 and 2,000 nodes that define a polyline.
type Way struct {
	ID      ID
	Tags    Tags
	info    Info
	hasInfo bool
	NodeIDs []ID
}

var _ Entity = (*Way)(nil)

// GetID returns the ID of the way. It implements Entity.
func (w *Way) GetID() ID {
	return w.ID
}

// GetTags returns the Tags of the way. It implements Entity.
func (w *Way) GetTags() Tags {
	return w.Tags
}

// GetInfo returns the Info of the way and true. If the way has no Info,
// GetInfo returns the zero Info and false. It implements Entity.
func (w *Way) GetInfo() (Info, bool) {
	return w.info, w.hasInfo
}

// SetInfo sets the Info of the way. After the call, GetInfo returns info and
// true.
func (w *Way) SetInfo(info Info) {
	w.info = info
	w.hasInfo = true
}

func (w *Way) isEntity() {}

// EntityType is an enumeration of PBF entity types.
type EntityType int32

const (
	// NODE denotes that the member is a node.
	NODE EntityType = iota

	// WAY denotes that the member is a way.
	WAY

	// RELATION denotes that the member is a relation.
	RELATION
)

// Member is one entity in the member list of a Relation. ID and Type
// identify the entity. Role states the function of the entity in the
// relation, for example "outer" or "inner". Role can be empty.
type Member struct {
	ID   ID
	Type EntityType
	Role string
}

// Relation is a multipurpose data structure that documents a relationship
// between two or more data entities (nodes, ways, and/or other relations).
type Relation struct {
	ID      ID
	Tags    Tags
	info    Info
	hasInfo bool
	Members []Member
}

var _ Entity = (*Relation)(nil)

// GetID returns the ID of the relation. It implements Entity.
func (r *Relation) GetID() ID {
	return r.ID
}

// GetTags returns the Tags of the relation. It implements Entity.
func (r *Relation) GetTags() Tags {
	return r.Tags
}

// GetInfo returns the Info of the relation and true. If the relation has no
// Info, GetInfo returns the zero Info and false. It implements Entity.
func (r *Relation) GetInfo() (Info, bool) {
	return r.info, r.hasInfo
}

// SetInfo sets the Info of the relation. After the call, GetInfo returns
// info and true.
func (r *Relation) SetInfo(info Info) {
	r.info = info
	r.hasInfo = true
}

func (r *Relation) isEntity() {}
