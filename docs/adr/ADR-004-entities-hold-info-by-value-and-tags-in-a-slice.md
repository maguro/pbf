# ADR-004: Entities Hold Their Info by Value and Their Tags in a Slice

## Status

Accepted

## Context

Package `model` has three entity types: `Node`, `Way`, and `Relation`. Before
this decision, each type had these two fields:

- `Tags map[string]string`
- `Info *Info`

The `Entity` interface had the methods `GetTags() map[string]string` and
`GetInfo() *Info`. The doc comment of `GetInfo` said that it returns nil if
the entity has no Info.

The decoder allocated a map and an `Info` for each entity that it returned.
It allocated the map also when the entity had no tags. It allocated the `Info`
also when the file had no info for the entity.

The file `testdata/greater-london.osm.pbf` has 3.20M entities. The decoder
made 11.31M allocations when it decoded this file. Because the decoder
allocated one `Info` and one map for each entity, 6.40M of these allocations
were `Info` values and maps. Each allocation adds
work for the allocator and for the garbage collector.

### The format

The PBF format page on the OSM wiki
([revision 3120334](https://wiki.openstreetmap.org/w/index.php?oldid=3120334))
gives these rules:

- A node, a way, or a relation keeps its tags in two parallel arrays, `keys`
  and `vals`. Dense nodes keep the tags of all nodes in one array,
  `keys_vals`.
- The page gives no order for the tags of an entity. It does not say whether
  a key can occur two times in one entity.
- `info` is an optional field of a node, a way, or a relation. If the field is
  absent, the file has no info for the entity.
- In the `Info` message, `version` has the default value -1. Thus a reader
  gets -1 when an `Info` message has no `version` field.

The Tags page on the OSM wiki
([revision 3110845](https://wiki.openstreetmap.org/w/index.php?oldid=3110845))
says: "each collection may only contain a key once".

## Decision

### Info

`Node`, `Way`, and `Relation` hold an `Info` value, not an `*Info`. Each
type also holds a flag that is true when the entity has an `Info`. Both
fields are unexported:

- `info Info`
- `hasInfo bool`

Each type has these methods:

- `SetInfo(info Info)` sets the `Info` and sets the flag to true.
- `GetInfo() (Info, bool)` returns the `Info` and the flag. When the flag is
  false, it returns the zero `Info`.

The `Entity` interface has `GetInfo`. The decoder calls `SetInfo` when the
file has info for the entity.

When an `Info` message has no `version` field, the decoder sets
`Info.Version` to -1, as the format specifies. The value -1 does not mean
that the entity has no info.

### Tags

Package `model` has these types:

- `Tag`, a struct with the fields `Key string` and `Value string`.
- `Tags`, a slice of `Tag`.

`Node`, `Way`, and `Relation` have the field `Tags Tags`.
`Entity.GetTags` returns `Tags`. The decoder sets `Tags` to nil when an
entity has no tags.

`Tags` has these methods:

- `Find(key string) string` returns the value of the first tag that has the
  key. It returns an empty string if no tag has the key.
- `HasTag(key string) bool` returns true if a tag has the key.
- `Map() map[string]string` returns a new map of the tags.

### Order and repeated keys

The decoder puts the tags of an entity in the order of the file. If a key
occurs two times in the file, the decoder keeps both tags.

The encoder writes the tags in the order of the slice. It does not sort the
tags. It does not remove a repeated key. A caller who wants sorted tags,
or unique keys, must sort the tags or remove the repeated keys before the
call to the encoder.

## Rationale

The figures in this section come from a benchmark that is not in the
repository. The benchmark decoded each file from memory and read all
entities. It ran 10 rounds on an Apple M3 Max with Go 1.27.4 and the default
number of workers. Each round ran each decoder one time on each file. The
tables give the medians that benchstat calculated.

Each decoder is a copy of the code at commit `2db5030`:

- "Before" is the code at `2db5030`.
- "Tags" changes only the tags, as the Decision section specifies.
- "Tags and Info" changes the tags and the info, as the Decision section
  specifies.

A test of the benchmark checked that the three decoders return the same
number of entities and the same number of tags for each file.

In the "Tags and Info" decoder, the flag was an exported field, `HasInfo`.
The Decision section makes the flag and the `Info` unexported. The entity
types have the same fields in the same order, so this change does not
change the size of an entity.

### Tags in a slice make the decoder faster

| File | Before | Tags | Tags and Info |
| --- | --- | --- | --- |
| `bremen` | 70.3 ms | 56.5 ms | 57.0 ms |
| `san-francisco` | 136.7 ms | 107.4 ms | 107.6 ms |
| `greater-london` | 118.7 ms | 92.8 ms | 92.6 ms |

The slice removes the map of each entity. An entity with no tags gets no
allocation for its tags. An entity with tags gets one allocation, for the
array of the slice.

### Info by value removes one allocation for each entity

| File | Before | Tags | Tags and Info |
| --- | --- | --- | --- |
| `bremen` | 5.75M | 4.07M | 2.43M |
| `san-francisco` | 13.81M | 9.62M | 5.52M |
| `greater-london` | 11.31M | 8.05M | 4.85M |

The `Info` is in the same allocation as its entity. This part of the decision
did not make the decoder faster. benchstat compared the "Tags" column with
the "Tags and Info" column of the time table. It found no significant
difference for any file (p > 0.5).

### Tags in a slice decrease the allocated bytes

| File | Before | Tags | Tags and Info |
| --- | --- | --- | --- |
| `bremen` | 528 MiB | 423 MiB | 427 MiB |
| `san-francisco` | 1,154 MiB | 913 MiB | 920 MiB |
| `greater-london` | 1,019 MiB | 780 MiB | 787 MiB |

All of the decrease comes from the tags. The `Info` part of the decision adds
bytes, because each entity holds a full `Info` value. For `greater-london`,
benchstat found an increase of 0.9%. For the other files, it found no
significant difference.

### The `Info` type keeps the structure of the format

The format keeps the metadata of an entity in a separate `Info` message.
Package `model` keeps the `Info` type for the same data. A field of `Info`
has the same name and meaning as the field of the message.

### A presence flag follows the format, and -1 does not

The format marks an entity that has no info with an absent `info` field. It
gives no value of `Info` for this case. The value -1 marks an `Info` message
that has no `version` field. Such a message can still have a timestamp, a
changeset, a user ID, and a user name. If -1 marked "no info", the decoder
could not return these fields.

### `SetInfo` keeps the flag and the `Info` in agreement

The flag and the `Info` must change together. Only `SetInfo` can set the
`Info`, and `SetInfo` also sets the flag. Thus a caller cannot set an `Info`
and leave the flag false. The caller does not need to know about the flag.

### The caller controls the order of the tags

The format gives no order for the tags. A slice keeps the order that the
caller gives. Thus the encoder writes the same bytes each time for the same
entities, with no sort.

The OSM data model allows a key only one time in an entity. The format page
does not state this rule. The decoder and the encoder do not check the rule.
A caller who needs the rule checks it.

## Consequences

### Positive

- The decoder uses less time and makes fewer allocations, as the Rationale
  section shows.
- An entity with no tags, or with no info, has no extra allocation.

### Negative

- The change breaks the public API of package `model`. Code that uses
  `Tags[key]`, a `range` with a key and a value over `Tags`, or a check for a
  nil `Info` does not compile. v2 has no release, so no released caller uses
  this API.
- `Find` and `HasTag` read the tags one after the other until they find the
  key. A lookup in a map does not read all tags.
- A caller must check the bool from `GetInfo` before the caller uses the
  `Info`. When the bool is false, the `Info` is the zero value. In the zero
  value, `Visible` is false. Before this decision, the decoder returned an
  `Info` with `Visible` set to true for an entity that had no info.
- Outside package `model`, a struct literal cannot set the `Info` of an
  entity. The caller makes the entity, and then calls `SetInfo`.
- A decoded entity can have two tags with the same key. Before this decision,
  the map kept one of them.
- The encoder no longer sorts the tags. Two slices that hold the same tags in
  a different order give different bytes.

### Accepted Trade-Off

The project accepts two costs in exchange for a faster decoder with fewer
allocations. A lookup by key is less convenient. The caller must check the
bool from `GetInfo`.

## Rejected Alternatives

### Keep the map, and use a nil map for an entity with no tags

This change keeps the API of `Tags`. An earlier run of the same benchmark
measured it against the code at `2db5030` and against the slice of this
decision:

| File | Before | Nil map | Slice |
| --- | --- | --- | --- |
| `bremen` | 71.6 ms | 64.4 ms | 57.3 ms |
| `san-francisco` | 141.0 ms | 123.4 ms | 112.6 ms |
| `greater-london` | 127.2 ms | 115.4 ms | 97.3 ms |

A map that holds tags makes more allocations than a slice, because the map
allocates again when it grows. The slice was faster on each file.

### Put the fields of `Info` directly in each entity type

This change removes the `Info` type. It gives the same allocations as an
`Info` value. It does not keep the structure of the format.

### Embed `Info` in each entity type

With struct embedding, a caller can read `node.Version` and
`node.Info.Version`. Two names for one field give no benefit.

### Export the flag as the field `HasInfo`

With an exported `Info` field and an exported `HasInfo` field, a caller can
make an entity with a struct literal. But a caller who sets `Info` must
also set `HasInfo`. If the caller does not set `HasInfo`, `GetInfo` returns
false, and the encoder does not see the `Info`. The caller must know a rule
of the type that the type can keep itself.

### Use a `Version` of -1 to mark an entity with no info

The Rationale section gives the reason. The value -1 has a different meaning
in the format.

### Put the presence flag in `Info`

A field such as `Valid bool` in `Info` keeps the flag with the data when a
caller copies an `Info`. But the presence of info is a fact about the entity,
not about the info. With the flag in the entity, `Info` holds only the data
of the `Info` message.

### Sort the tags in the encoder

The encoder sorted the keys of the map before this decision. With a map, the
sort gave the same bytes each time, because Go does not keep the order of a
map. A slice keeps its order, so the sort has no use for this purpose.

ADR-001 gives "the same bytes on each run" as a consequence, and it says that
the encoder sorts the tags of each entity by key. With this decision, the
same input still gives the same bytes, because the slice order is fixed. The
change that implements this decision also changes that sentence of ADR-001.

## Non-Goals

- Issue #13 (the encoder panics on a node with no Info) and issue #14 (the
  decoder panics on dense nodes without metadata). This decision defines
  how an entity marks that it has no info, but it does not fix these
  issues.
- The `Visible` field and history files (issue #24).
- The fields of `Info`, and the types of `NodeIDs` and `Members`.
- The extra bytes that the buffer pools of the decoder allocate.
