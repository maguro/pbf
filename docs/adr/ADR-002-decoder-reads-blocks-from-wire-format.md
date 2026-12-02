# ADR-002: The Decoder Reads Primitive Blocks from the Wire Format

## Status

Proposed

## Context

The decoder turns each primitive block of a file into entities of package
`model`. Before this decision, `parsePrimitiveBlock` in
`internal/decoder/primitive.go` used `proto.Unmarshal` to decode the whole
block into the generated types of package `internal/pb`. Then it copied the
values of those types into the entities.

This design allocated memory for most data two times. `proto.Unmarshal`
allocated a message for each node, way, relation, and info. It also allocated
a slice for each repeated field. The copy then allocated the entities.

A file holds many primitive blocks. Each goroutine of the decoder decodes
blocks one after the other. Thus a goroutine can use the memory of one block
again for the next block.

`proto.Unmarshal` accepts or rejects each block. It rejects a block that is
not valid protobuf. It also rejects a block that does not set a required
field of `osm.proto`. The code after `proto.Unmarshal` panics for some blocks
that `proto.Unmarshal` accepts. An example is a string index that is larger
than the string table.

## Decision

`parsePrimitiveBlock` reads the fields of a primitive block from the wire
format with package `protowire`. It does not use `proto.Unmarshal` or the
message types of package `internal/pb`.

The decoder writes the values of repeated fields into buffers. A
`sync.Pool` holds these buffers, and the decoder uses them again for the next
block. No entity refers to the memory of these buffers.

For each block, `parsePrimitiveBlock` returns an error in the same cases as
the design that used `proto.Unmarshal`. It also panics in the same cases. When
it returns entities, they are equal to the entities that the earlier design
returned. The error values are different. They do not wrap `proto.Error`.

To get this result, `parsePrimitiveBlock` checks the wire format while it
reads the block. If this read panics, `parsePrimitiveBlock` calls
`validatePrimitiveBlock`. This function checks the block against the rules of
`proto.Unmarshal`. If the block breaks a rule, `parsePrimitiveBlock` returns
the error of `validatePrimitiveBlock`. If the block breaks no rule,
`parsePrimitiveBlock` panics again.

## Rationale

### The decoder allocates less memory

The decoder no longer allocates a generated message for each node, way,
relation, and info. It no longer allocates a slice for each repeated field.
`BenchmarkDecodeLondon` and `BenchmarkDecodeLondonZstd` in `bench_test.go`
show the result. The base is commit `3d6ace8`. The command
`make bench-compare BASE=3d6ace8` runs the same comparison.

| Benchmark | Allocations | Bytes |
| --- | --- | --- |
| `DecodeLondon` | 16.5M to 11.3M (−32%) | 1.25 GiB to 0.90 GiB (−28%) |
| `DecodeLondonZstd` | 16.5M to 11.3M (−32%) | 1.46 GiB to 1.01 GiB (−31%) |

### The decoder decodes a block in less time

A benchmark that is not in the repository measured the time of
`parsePrimitiveBlock` alone. It decodes each block of
`testdata/greater-london.osm.pbf` in one goroutine, from blocks that it
unpacked before the timer starts. The benchmark ran on an Apple M3 Max with
Go 1.27, and benchstat compared it with commit `3d6ace8`. In two comparisons,
`parsePrimitiveBlock` used 15% and 22% less time.

### One pass reads each block one time

`parsePrimitiveBlock` checks the wire format in the same pass that reads the
values. `validatePrimitiveBlock` runs only after a panic. Thus, for a file
that causes no panic, the decoder reads each block one time.

## Consequences

### Positive

- The decoder makes fewer allocations, so the garbage collector does less
  work.
- `internal/decoder/primitive_proto_test.go` compares `parsePrimitiveBlock`
  with a decoder that uses `proto.Unmarshal`. The test compares the entities
  and checks that both decoders return an error, or both panic. It does this
  for `testdata/sample.osm.pbf`, for `testdata/edge-cases.osm.pbf`, for
  hand-made edge cases, and in a fuzz target. A difference in these cases
  causes a test failure.

### Negative

- The field numbers and the default values of `osm.proto` are in
  `internal/decoder/wire.go`. The rules for valid messages are in
  `internal/decoder/validate.go`. A person writes these files by hand. A
  change to `osm.proto` needs changes in `wire.go`, `validate.go`, and
  `primitive.go`.
- The decoder has more code. The change adds about 1,400 lines to
  `internal/decoder`. This number includes the comparison test.
- The pool can keep a buffer at the size of the largest block that the
  decoder put in it. Nobody measured the peak memory of the pool on a planet
  file.
- A caller cannot use `errors.Is(err, proto.Error)` to identify a block that
  is not valid.

### Accepted Trade-Off

The project keeps a hand-written copy of part of `osm.proto` in exchange for
fewer allocations and a faster decoder. The comparison test and the fuzz
target find a difference between the copy and `osm.proto` only for the cases
that they run.

## Rejected Alternatives

### Keep `proto.Unmarshal`

Keep the design that decoded each block with `proto.Unmarshal` and then copied
the values into entities. This design needs no hand-written copy of
`osm.proto`, but it keeps the allocations that the Rationale section shows.

### Check the block first, then decode it

Run `validatePrimitiveBlock` on each block. Then decode the block with no
checks. This design keeps the code that checks a block apart from the code
that decodes it. A
prototype of this design read each block two times. With the benchmark of the
Rationale section, the prototype used about 24% more time than the design
that used `proto.Unmarshal`.

## Non-Goals

- The decoder for the header block, the blob headers, and the blobs. This
  code still uses `proto.Unmarshal`.
- The encoder.
- The stage that collects blobs into batches before the workers decode them.
- The types of package `model`.
- Change sets. Before and after this decision, the decoder checks change
  sets but does not return them.
