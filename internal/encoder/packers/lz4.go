// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package packers

import (
	"bytes"

	"github.com/pierrec/lz4"

	"m4o.io/pbf/v2/internal/pb"
)

// Lz4Packer compresses the data of a blob with LZ4.
type Lz4Packer struct {
	*base
	buf bytes.Buffer
}

// NewLz4Packer returns an empty Lz4Packer.
func NewLz4Packer() *Lz4Packer {
	p := Lz4Packer{}
	p.base = newBasePacker(lz4.NewWriter(&p.buf))

	return &p
}

// SaveTo puts the packed data in the Lz4Data field of blob. Call SaveTo only
// after Close.
func (p *Lz4Packer) SaveTo(blob *pb.Blob) {
	blob.Data = &pb.Blob_Lz4Data{Lz4Data: p.buf.Bytes()}
}
