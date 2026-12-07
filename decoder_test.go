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
	"bytes"
	"context"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestDecodeSample(t *testing.T) {
	publicDecodeOsmPbf(t, "testdata/sample.osm.pbf", 339)
}

func publicDecodeOsmPbf(t *testing.T, file string, expectedEntries int) {
	in, err := os.Open(file)
	if err != nil {
		t.Errorf("Error reading file: %v", err)
	}

	defer in.Close()

	// decode header blob
	decoder, err := NewDecoder(context.Background(), in)
	if err != nil {
		t.Errorf("Error reading blob header: %v", err)
	}

	assert.Equal(t, reflect.TypeOf(Header{}), reflect.TypeOf(decoder.Header))

	// decode elements
	var nEntries int

	for {
		objs, err := decoder.Decode()
		if err != nil {
			if err != io.EOF {
				t.Errorf("Error decoding%v", err)
			} else {
				break
			}
		}

		for _, obj := range objs {
			assert.NotEqual(t, reflect.TypeOf(Header{}), reflect.TypeOf(obj))
		}

		nEntries = nEntries + len(objs)
	}

	assert.Equal(t, expectedEntries, nEntries, "Incorrect number of elements")
}

// doneOnlyContext is a context type that the context package does not
// know. For each child of a doneOnlyContext, context.WithCancel starts a
// goroutine. The goroutine stops when the caller cancels the child.
type doneOnlyContext struct {
	done chan struct{}
}

func (c doneOnlyContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c doneOnlyContext) Done() <-chan struct{}       { return c.done }
func (c doneOnlyContext) Value(any) any               { return nil }

func (c doneOnlyContext) Err() error {
	select {
	case <-c.done:
		return context.Canceled
	default:
		return nil
	}
}

func TestNewDecoderFailureReleasesContext(t *testing.T) {
	parent := doneOnlyContext{done: make(chan struct{})}
	defer close(parent.done)

	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	_, err := NewDecoder(parent, bytes.NewReader(nil))
	require.Error(t, err)
}
