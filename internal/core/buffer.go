// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"bytes"
	"sync"
)

const bufferSize = 1024

var bufferPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, bufferSize))
	},
}

// PooledBuffer is a bytes.Buffer that comes from a shared pool. Call Close to
// put the buffer back in the pool.
type PooledBuffer struct {
	*bytes.Buffer
}

// NewPooledBuffer returns an empty PooledBuffer from the pool.
func NewPooledBuffer() *PooledBuffer {
	//nolint:forcetypeassert // bufferPool holds only *bytes.Buffer values.
	return &PooledBuffer{Buffer: bufferPool.Get().(*bytes.Buffer)}
}

// Close empties b and puts it back in the pool. Close always returns nil. Do
// not use b, or a slice that b returned, after Close.
func (b *PooledBuffer) Close() error {
	b.Reset()
	bufferPool.Put(b.Buffer)

	return nil
}
