// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package packers

import (
	"bytes"
	"compress/zlib"

	"m4o.io/pbf/v2/internal/pb"
)

// ZlibPacker compresses the data of a blob with zlib.
type ZlibPacker struct {
	*base
	buf bytes.Buffer
}

// NewZlibPacker returns an empty ZlibPacker.
func NewZlibPacker() *ZlibPacker {
	p := ZlibPacker{}
	p.base = newBasePacker(zlib.NewWriter(&p.buf))

	return &p
}

// SaveTo puts the packed data in the ZlibData field of blob. Call SaveTo only
// after Close.
func (p *ZlibPacker) SaveTo(blob *pb.Blob) {
	blob.Data = &pb.Blob_ZlibData{ZlibData: p.buf.Bytes()}
}
