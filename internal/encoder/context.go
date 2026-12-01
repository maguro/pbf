// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package encoder

import "io"

// Context holds the writer and the compression of an encoder.
type Context struct {
	w           io.Writer
	compression BlobCompression
}

// NewContext returns a Context that writes to w with compression.
func NewContext(w io.Writer, compression BlobCompression) *Context {
	return &Context{
		w:           w,
		compression: compression,
	}
}
