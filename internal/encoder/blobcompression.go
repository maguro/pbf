// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package encoder

//go:generate stringer -type=BlobCompression

// BlobCompression is the compression that the encoder applies to the data of
// a blob.
type BlobCompression int

// The encoder can apply these compressions.
const (
	RAW BlobCompression = iota
	ZLIB
	LZMA
	LZ4
	ZSTD
)
