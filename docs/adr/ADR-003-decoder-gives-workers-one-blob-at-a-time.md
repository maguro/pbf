# ADR-003: The Decoder Gives Each Worker One Blob at a Time

## Status

Proposed

## Context

The decoder reads the blobs of a file in order. A pool of goroutines, the
workers, decodes the blobs into entities. The decoder gives the entities to
the caller in file order.

Before this decision, a stage between the blob reader and the workers collected
the blobs into batches. The blob reader is the stage that
`decoder.GenerateBlobReader` makes. `decoder.go` called `rill.Batch` with a batch size of 16
and a timeout of one second. Then `rill.OrderedFlatMap` gave each batch to a
worker. The worker decoded the blobs of its batch one after the other, in one
goroutine. A caller could change the batch size with `WithProtoBatchSize`. The
`pbf info` command had the `-u` flag for this option.

The batch stage made the decoder slower and caused it to use more memory:

- One worker decoded all blobs of a batch. Other workers could not decode
  blobs of that batch.
- Each worker kept the entities of its full batch until the caller read
  them. With 13 workers and a batch size of 16, the entities of up to 208
  blobs were in memory at the same time. A blob of a planet file holds many
  entities, so this memory was large on a planet file. Each of the first
  five blobs of the planet file `planet-261019.osm.pbf` holds 224,000 to
  240,000 entities. A blob of `testdata/greater-london.osm.pbf` holds about
  8,000 entities.

## Decision

The decoder has no batch stage. `decoder.go` calls `rill.OrderedMap`, which
gives one blob at a time to each worker. The worker calls
`decoder.DecodeBlob` to decode the blob.

The decoder has no option for a batch size. `WithProtoBatchSize`,
`DefaultBatchSize`, and the `-u` flag of `pbf info` do not exist.

## Rationale

### The decoder decodes a file in less time

`BenchmarkDecodeLondon` and `BenchmarkDecodeLondonZstd` in `bench_test.go`
show the result. The base is commit `915ad38`, which has the batch stage. The
command `make bench-compare BASE=915ad38` runs the same comparison.

| Benchmark | Time |
| --- | --- |
| `DecodeLondon` | 170.5 ms to 155.0 ms (−9%) |
| `DecodeLondonZstd` | 125.5 ms to 96.7 ms (−23%) |

### The decoder uses less memory on a large file

A run that is not in the repository decoded the planet file
`planet-261019.osm.pbf` (95.5 GB) one time with each batch size. The run
used the decoder of commit `b1f6c1f`, which is from before ADR-002. It used
13 workers on an Apple M3 Max with Go 1.27.3. No log of this run is in the
repository.

| Batch size | Wall time | System CPU time | Peak memory |
| --- | --- | --- | --- |
| 16 | 46m42s | 12,484 s | 12.5 GB |
| 1 | 8m43s | 261 s | 2.9 GB |

Both runs decoded 12,190,337,828 entities. A heap profile of the run with
batch size 16 showed 7.7 GB of live heap after two minutes. Of this heap,
6.9 GB was the entities of decoded blobs that waited for the caller.

### No batch size made the decoder faster

A benchmark that is not in the repository measured the decode time of each
batch size at commit `915ad38`. The benchmark decodes each file from memory
with `WithNCpus` and `WithProtoBatchSize`, and reads all entities. It ran 6
times for each case on an Apple M3 Max with Go 1.27.4. The table gives the
median time in milliseconds.

| File | Workers | Size 1 | Size 2 | Size 4 | Size 8 | Size 16 |
| --- | --- | --- | --- | --- | --- | --- |
| `bremen` | 3 | 134.0 | 131.6 | 135.0 | 147.9 | 147.2 |
| `bremen` | 13 | 70.6 | 74.7 | 74.0 | 82.4 | 110.2 |
| `san-francisco` | 3 | 269.8 | 256.3 | 259.8 | 278.1 | 294.1 |
| `san-francisco` | 13 | 134.8 | 142.3 | 154.3 | 168.3 | 189.5 |
| `greater-london` | 3 | 240.1 | 242.8 | 243.0 | 261.2 | 277.2 |
| `greater-london` | 13 | 122.1 | 133.6 | 150.9 | 141.2 | 165.4 |

benchstat compared each size with size 1. No size was faster than size 1
with p < 0.05. Sizes 8 and 16 were slower in all cases. Thus an option for
the batch size has no use.

## Consequences

### Positive

- The decoder decodes files in less time, as the Rationale section shows.
- The decoder uses less peak memory on a large file, as the Rationale
  section shows.
- The decoder has fewer options.

### Negative

- The change removes `WithProtoBatchSize` and `DefaultBatchSize` from the
  public API. It also removes the `-u` flag of `pbf info`. A caller that uses
  them does not compile. v2 has no release, so no released caller uses them.
- The decoder allocates more bytes. Against commit `915ad38`,
  `DecodeLondon` allocates 17% more bytes (922 MiB to 1,081 MiB).
  `DecodeLondonZstd` allocates 25% more bytes (1.00 GiB to 1.25 GiB). A
  memory profile shows the increase in two pools. One pool holds the
  buffers of `parsePrimitiveBlock`. The other pool holds the buffers that
  keep the output of `unpack`. With the batch stage, a worker kept one
  `unpack` buffer for all blobs of its batch. Now the worker gets an `unpack`
  buffer from the pool for each blob. Before and after this decision,
  `parsePrimitiveBlock` gets its buffers from its pool for each block.
  Nobody measured why that pool now allocates more.

### Accepted Trade-Off

The project accepts more allocated bytes in exchange for less decode time
and less peak memory on a large file.

## Rejected Alternatives

### Keep the batch stage with a default batch size of 1

Keep `WithProtoBatchSize`. Change `DefaultBatchSize` to 1. This gives the
same default speed. But the option has no use, as the Rationale section
shows. A caller who sets a larger size gets a slower decoder and more memory
use.

### Keep the batch stage with a batch size of 16

Keep the design that the Context section describes. This keeps the time and
the memory use that the Rationale section shows.

## Non-Goals

- The extra bytes that the pools allocate. This decision does not change the
  pools.
- The number of workers and its default value.
- The order of the entities. The decoder gives the entities to the caller in
  file order, before and after this decision.
- The types of package `model`.
