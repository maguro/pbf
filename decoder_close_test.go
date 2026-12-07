// SPDX-FileCopyrightText: the original author or authors
// SPDX-License-Identifier: Apache-2.0

package pbf

import (
	"context"
	"io"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

// closeWatchReader fails the test when the decoder reads from it after closed is true.
type closeWatchReader struct {
	t      *testing.T
	r      io.Reader
	closed atomic.Bool
}

func (c *closeWatchReader) Read(p []byte) (int, error) {
	if c.closed.Load() {
		c.t.Error("decoder read from the input stream after Close returned")
	}

	return c.r.Read(p)
}

func TestDecoderCloseStopsPipeline(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	f, err := os.Open("testdata/greater-london.osm.pbf")
	require.NoError(t, err)

	defer f.Close()

	in := &closeWatchReader{t: t, r: f}

	d, err := NewDecoder(context.Background(), in, WithNCpus(2))
	require.NoError(t, err)

	_, err = d.Decode()
	require.NoError(t, err)

	d.Close()
	in.closed.Store(true)
}
