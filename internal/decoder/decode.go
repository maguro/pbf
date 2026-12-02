// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package decoder

import (
	"log/slog"

	"m4o.io/pbf/v2/internal/core"
	"m4o.io/pbf/v2/internal/pb"
	"m4o.io/pbf/v2/model"
)

// DecodeBlob unpacks one primitive blob and returns the entities of its
// primitive block.
func DecodeBlob(blob *pb.Blob) ([]model.Entity, error) {
	buf := core.NewPooledBuffer()
	defer buf.Close()

	unpacked, err := unpack(buf, blob)
	if err != nil {
		slog.Error("unable to unpack blob", "error", err)

		return nil, err
	}

	entities, err := parsePrimitiveBlock(unpacked)
	if err != nil {
		slog.Error("unable to parse block", "error", err)

		return nil, err
	}

	return entities, nil
}
