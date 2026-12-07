// Copyright 2017-24 the original author or authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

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
