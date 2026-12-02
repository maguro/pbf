// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// fieldKind tells how validateMessage reads a field. The zero fieldKind tells
// that osm.proto does not declare the field.
type fieldKind int

const (
	// varintField is the kind of a singular varint field.
	varintField fieldKind = iota + 1

	// varintsField is the kind of a repeated varint field. The field can be
	// packed or not packed.
	varintsField

	// bytesField is the kind of a string field or a bytes field.
	bytesField

	// messageField is the kind of a message field. The field can be singular
	// or repeated.
	messageField
)

// maxFieldNumber is the largest field number in a message of osm.proto that
// the decoder reads.
const maxFieldNumber = blockLonOffset

// fieldSpec tells how validateMessage reads one field.
type fieldSpec struct {
	kind     fieldKind
	message  *messageSpec
	required bool
}

// messageSpec holds the fields of one message of osm.proto. The index of a
// field in fields is its field number.
type messageSpec struct {
	name   string
	fields [maxFieldNumber + 1]fieldSpec
}

var (
	infoSpec = messageSpec{name: "Info", fields: [maxFieldNumber + 1]fieldSpec{
		infoVersion:   {kind: varintField},
		infoTimestamp: {kind: varintField},
		infoChangeset: {kind: varintField},
		infoUID:       {kind: varintField},
		infoUserSid:   {kind: varintField},
		infoVisible:   {kind: varintField},
	}}

	nodeSpec = messageSpec{name: "Node", fields: [maxFieldNumber + 1]fieldSpec{
		entityID:   {kind: varintField, required: true},
		entityKeys: {kind: varintsField},
		entityVals: {kind: varintsField},
		entityInfo: {kind: messageField, message: &infoSpec},
		nodeLat:    {kind: varintField, required: true},
		nodeLon:    {kind: varintField, required: true},
	}}

	denseInfoSpec = messageSpec{name: "DenseInfo", fields: [maxFieldNumber + 1]fieldSpec{
		infoVersion:   {kind: varintsField},
		infoTimestamp: {kind: varintsField},
		infoChangeset: {kind: varintsField},
		infoUID:       {kind: varintsField},
		infoUserSid:   {kind: varintsField},
		infoVisible:   {kind: varintsField},
	}}

	denseNodesSpec = messageSpec{name: "DenseNodes", fields: [maxFieldNumber + 1]fieldSpec{
		denseID:       {kind: varintsField},
		denseInfo:     {kind: messageField, message: &denseInfoSpec},
		denseLat:      {kind: varintsField},
		denseLon:      {kind: varintsField},
		denseKeysVals: {kind: varintsField},
	}}

	waySpec = messageSpec{name: "Way", fields: [maxFieldNumber + 1]fieldSpec{
		entityID:   {kind: varintField, required: true},
		entityKeys: {kind: varintsField},
		entityVals: {kind: varintsField},
		entityInfo: {kind: messageField, message: &infoSpec},
		wayRefs:    {kind: varintsField},
		wayLat:     {kind: varintsField},
		wayLon:     {kind: varintsField},
	}}

	relationSpec = messageSpec{name: "Relation", fields: [maxFieldNumber + 1]fieldSpec{
		entityID:         {kind: varintField, required: true},
		entityKeys:       {kind: varintsField},
		entityVals:       {kind: varintsField},
		entityInfo:       {kind: messageField, message: &infoSpec},
		relationRolesSid: {kind: varintsField},
		relationMemids:   {kind: varintsField},
		relationTypes:    {kind: varintsField},
	}}

	changeSetSpec = messageSpec{name: "ChangeSet", fields: [maxFieldNumber + 1]fieldSpec{
		changeSetID: {kind: varintField, required: true},
	}}

	primitiveGroupSpec = messageSpec{name: "PrimitiveGroup", fields: [maxFieldNumber + 1]fieldSpec{
		groupNodes:      {kind: messageField, message: &nodeSpec},
		groupDense:      {kind: messageField, message: &denseNodesSpec},
		groupWays:       {kind: messageField, message: &waySpec},
		groupRelations:  {kind: messageField, message: &relationSpec},
		groupChangeSets: {kind: messageField, message: &changeSetSpec},
	}}

	stringTableSpec = messageSpec{name: "StringTable", fields: [maxFieldNumber + 1]fieldSpec{
		stringTableS: {kind: bytesField},
	}}

	primitiveBlockSpec = messageSpec{name: "PrimitiveBlock", fields: [maxFieldNumber + 1]fieldSpec{
		blockStringTable:     {kind: messageField, message: &stringTableSpec, required: true},
		blockGroup:           {kind: messageField, message: &primitiveGroupSpec},
		blockGranularity:     {kind: varintField},
		blockDateGranularity: {kind: varintField},
		blockLatOffset:       {kind: varintField},
		blockLonOffset:       {kind: varintField},
	}}
)

// validatePrimitiveBlock returns an error if proto.Unmarshal into a
// pb.PrimitiveBlock returns an error for b. Otherwise it returns nil.
func validatePrimitiveBlock(b []byte) error {
	return validateMessage(&primitiveBlockSpec, b)
}

// validateMessage returns an error if b is not a valid encoding of the message
// that spec holds. A field with a wire type that does not agree with spec is an
// unknown field.
func validateMessage(spec *messageSpec, b []byte) error {
	var seen uint32

	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}

		if num > protowire.MaxValidNumber {
			return fmt.Errorf("%s field %d: %w", spec.name, num, errFieldNumber)
		}

		b = b[n:]

		var field fieldSpec
		if num <= maxFieldNumber {
			field = spec.fields[num]
		}

		n, known, err := validateField(field, num, typ, b)
		if err != nil {
			return fmt.Errorf("%s field %d: %w", spec.name, num, err)
		}

		if known {
			seen |= 1 << num
		}

		b = b[n:]
	}

	for num, field := range spec.fields {
		if field.required && seen&(1<<num) == 0 {
			return fmt.Errorf("%s field %d: %w", spec.name, num, errRequiredField)
		}
	}

	return nil
}

// validateField checks the value at the start of b of the field with number
// num and wire type typ. It returns the length of the value, and it reports
// whether field and typ agree.
func validateField(field fieldSpec, num protowire.Number, typ protowire.Type, b []byte) (n int, known bool, err error) {
	known = true

	switch {
	case (field.kind == varintField || field.kind == varintsField) && typ == protowire.VarintType:
		_, n = protowire.ConsumeVarint(b)
	case field.kind == varintsField && typ == protowire.BytesType:
		var v []byte

		v, n = protowire.ConsumeBytes(b)
		if n >= 0 && !validVarints(v) {
			return 0, false, errPackedField
		}
	case field.kind == bytesField && typ == protowire.BytesType:
		_, n = protowire.ConsumeBytes(b)
	case field.kind == messageField && typ == protowire.BytesType:
		var v []byte

		v, n = protowire.ConsumeBytes(b)
		if n >= 0 {
			if err := validateMessage(field.message, v); err != nil {
				return 0, false, err
			}
		}
	default:
		known = false
		n = protowire.ConsumeFieldValue(num, typ, b)
	}

	if n < 0 {
		return 0, false, protowire.ParseError(n)
	}

	return n, known, nil
}
