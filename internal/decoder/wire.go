// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"google.golang.org/protobuf/encoding/protowire"

	"m4o.io/pbf/v2/model"
)

// These constants are the field numbers of the messages in osm.proto.
const (
	stringTableS protowire.Number = 1

	blockStringTable     protowire.Number = 1
	blockGroup           protowire.Number = 2
	blockGranularity     protowire.Number = 17
	blockDateGranularity protowire.Number = 18
	blockLatOffset       protowire.Number = 19
	blockLonOffset       protowire.Number = 20

	groupNodes      protowire.Number = 1
	groupDense      protowire.Number = 2
	groupWays       protowire.Number = 3
	groupRelations  protowire.Number = 4
	groupChangeSets protowire.Number = 5

	// Node, Way, and Relation use the same numbers for these fields.
	entityID   protowire.Number = 1
	entityKeys protowire.Number = 2
	entityVals protowire.Number = 3
	entityInfo protowire.Number = 4

	nodeLat protowire.Number = 8
	nodeLon protowire.Number = 9

	wayRefs protowire.Number = 8
	wayLat  protowire.Number = 9
	wayLon  protowire.Number = 10

	relationRolesSid protowire.Number = 8
	relationMemids   protowire.Number = 9
	relationTypes    protowire.Number = 10

	denseID       protowire.Number = 1
	denseInfo     protowire.Number = 5
	denseLat      protowire.Number = 8
	denseLon      protowire.Number = 9
	denseKeysVals protowire.Number = 10

	// Info and DenseInfo use the same numbers for these fields.
	infoVersion   protowire.Number = 1
	infoTimestamp protowire.Number = 2
	infoChangeset protowire.Number = 3
	infoUID       protowire.Number = 4
	infoUserSid   protowire.Number = 5
	infoVisible   protowire.Number = 6

	changeSetID protowire.Number = 1
)

// These constants are the default values of fields in osm.proto.
const (
	defaultGranularity     = 100
	defaultDateGranularity = 1000
	defaultVersion         = -1
)

// Each byte of a varint except the last byte has continuationBit set.
const continuationBit = 0x80

var (
	// errRequiredField tells that a message does not set a field that
	// osm.proto marks as required.
	errRequiredField = errors.New("required field not set")

	// errFieldNumber tells that a message has a field number that is
	// larger than protowire.MaxValidNumber.
	errFieldNumber = errors.New("field number out of range")

	// errPackedField tells that a packed field holds bytes that are not
	// a sequence of valid varints.
	errPackedField = errors.New("invalid packed field")
)

// wireField is one field of an encoded message.
type wireField struct {
	num protowire.Number
	typ protowire.Type

	// varint holds the value of a field of the varint wire type.
	varint uint64

	// bytes holds the value of a field of the bytes wire type.
	bytes []byte
}

// consumeField reads the first field of b. It returns the field and the rest of
// b. It returns an error for each field that proto.Unmarshal rejects.
func consumeField(b []byte) (f wireField, rest []byte, err error) {
	tag, n := consumeVarint(b)
	if n < 0 {
		return wireField{}, nil, protowire.ParseError(n)
	}

	b = b[n:]

	num, typ := protowire.DecodeTag(tag)
	if num < protowire.MinValidNumber || num > protowire.MaxValidNumber {
		return wireField{}, nil, fmt.Errorf("field %d: %w", num, errFieldNumber)
	}

	f = wireField{num: num, typ: typ}

	switch typ {
	case protowire.VarintType:
		f.varint, n = consumeVarint(b)
	case protowire.BytesType:
		f.bytes, n = protowire.ConsumeBytes(b)
	default:
		n = protowire.ConsumeFieldValue(num, typ, b)
	}

	if n < 0 {
		return wireField{}, nil, protowire.ParseError(n)
	}

	return f, b[n:], nil
}

// consumeVarint reads the varint at the start of b. It returns the value and
// the length of the varint, or a negative length for an invalid varint.
func consumeVarint(b []byte) (v uint64, n int) {
	if len(b) > 0 && b[0] < continuationBit {
		return uint64(b[0]), 1
	}

	return protowire.ConsumeVarint(b)
}

// validVarints reports whether b holds a sequence of valid varints and nothing
// else.
func validVarints(b []byte) bool {
	// run counts the bytes of the current varint that have the continuation
	// bit set.
	run := 0

	for _, c := range b {
		switch {
		case c >= continuationBit:
			run++
			if run == binary.MaxVarintLen64 {
				return false
			}
		case run == binary.MaxVarintLen64-1 && c > 1:
			return false
		default:
			run = 0
		}
	}

	return run == 0
}

// isVarints reports whether a repeated varint field can have the wire type typ.
// The field is packed for the bytes wire type.
func isVarints(typ protowire.Type) bool {
	return typ == protowire.VarintType || typ == protowire.BytesType
}

func appendSint64s(dst []int64, f wireField) ([]int64, error) {
	if f.typ == protowire.VarintType {
		return append(dst, protowire.DecodeZigZag(f.varint)), nil
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, protowire.DecodeZigZag(v))
		b = b[n:]
	}

	return dst, nil
}

func appendSint32s(dst []int32, f wireField) ([]int32, error) {
	if f.typ == protowire.VarintType {
		return append(dst, decodeSint32(f.varint)), nil
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, decodeSint32(v))
		b = b[n:]
	}

	return dst, nil
}

func appendUIDs(dst []model.UID, f wireField) ([]model.UID, error) {
	if f.typ == protowire.VarintType {
		return append(dst, model.UID(decodeSint32(f.varint))), nil
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, model.UID(decodeSint32(v)))
		b = b[n:]
	}

	return dst, nil
}

func appendInt32s(dst []int32, f wireField) ([]int32, error) {
	if f.typ == protowire.VarintType {
		return append(dst, int32(f.varint)), nil //nolint:gosec // An int32 field keeps the low 32 bits.
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, int32(v)) //nolint:gosec // An int32 field keeps the low 32 bits.
		b = b[n:]
	}

	return dst, nil
}

func appendUint32s(dst []uint32, f wireField) ([]uint32, error) {
	if f.typ == protowire.VarintType {
		return append(dst, uint32(f.varint)), nil //nolint:gosec // A uint32 field keeps the low 32 bits.
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, uint32(v)) //nolint:gosec // A uint32 field keeps the low 32 bits.
		b = b[n:]
	}

	return dst, nil
}

func appendBools(dst []bool, f wireField) ([]bool, error) {
	if f.typ == protowire.VarintType {
		return append(dst, protowire.DecodeBool(f.varint)), nil
	}

	for b := f.bytes; len(b) > 0; {
		v, n := consumeVarint(b)
		if n < 0 {
			return dst, errPackedField
		}

		dst = append(dst, protowire.DecodeBool(v))
		b = b[n:]
	}

	return dst, nil
}

// decodeSint32 decodes the varint value of a sint32 field.
func decodeSint32(v uint64) int32 {
	return int32(protowire.DecodeZigZag(v & math.MaxUint32)) //nolint:gosec // A sint32 value fits in 32 bits.
}
