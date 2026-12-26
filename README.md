# MiniDynamo

An educational, Dynamo-inspired distributed key-value database built from first principles in Go, using the Amazon Dynamo paper as the primary conceptual reference.

The goal is to understand distributed database internals by designing, implementing, testing, and experimenting with each mechanism incrementally — including its guarantees, assumptions, failure modes, and trade-offs.

## Current Status

**Milestone 1 (Single-Node Key-Value Database) — In Progress**

Implemented so far in `internal/storage/`:

- **WAL record model & validation** ([record.go](internal/storage/record.go), [record_test.go](internal/storage/record_test.go))
  - `RecordType` (`RecordPut`, `RecordDelete`) and `Record` with arbitrary binary `[]byte` keys and values.
  - Size limits: max key `1 KiB`, max value `16 MiB`, plus shared structural bounds (`minRecordBodySize` = 13 bytes, `maxRecordBodySize`).
  - Sentinel errors for type, length, size, empty key, `DELETE` with value, and checksum failures.
- **Binary record encoder** ([encode.go](internal/storage/encode.go), [encode_test.go](internal/storage/encode_test.go))
  - Serializes validated records into length-prefixed frames with CRC32 (IEEE) checksums.
  - Returns `(nil, err)` on failure so callers never receive partially populated buffers.
- **Binary record decoder** ([decode.go](internal/storage/decode.go), [decode_test.go](internal/storage/decode_test.go))
  - Reads length prefix, distinguishes clean `io.EOF` from truncated `io.ErrUnexpectedEOF`, validates bounds before allocation, checks exact body-length consistency, verifies CRC32, and validates the reconstructed record.
  - Uses full slice expressions (`cap == len`) on decoded `Key`/`Value` slices to prevent cross-field overwrites on append.

Not yet implemented: WAL file management & recovery, in-memory index, gRPC/Protobuf API, node process, and CLI.

## WAL Record Format

All multi-byte integers are **big-endian**:

```text
Offset       Field           Size
-------------------------------------------
0–3          Record Length   4 bytes  (excludes this prefix)
4            Operation Type  1 byte   (1 = PUT, 2 = DELETE)
5–8          Key Length      4 bytes
9–12         Value Length    4 bytes
13..         Key             variable (1 B – 1 KiB)
..           Value           variable (0 B – 16 MiB; 0 B for DELETE)
last 4       CRC32 (IEEE)    4 bytes  (covers Type..Value)
```

## Requirements

- Go (compatible with the `go` directive in [go.mod](go.mod))
- Protocol Buffers compiler (`protoc`) and Go/gRPC generators (needed once `api/proto/` schemas are introduced)

No external Go dependencies are required yet.

## Build and Test

```sh
# Build all packages
go build ./...

# Run storage package tests (verbose)
go test -v ./internal/storage

# Run all tests with the race detector
go test -race ./...
```

## Project Structure

```text
minidynamo/
├── api/proto/             # Protobuf definitions (planned)
├── cmd/
│   ├── cli/               # CLI client (planned)
│   └── node/              # Node entrypoint (planned)
├── configs/               # Node/cluster configs (planned)
├── internal/
│   ├── api/               # Service layer (planned)
│   ├── node/              # Node lifecycle & config (planned)
│   ├── storage/           # WAL record types, encode, decode, tests
│   └── transport/grpc/    # gRPC server/client (planned)
├── scripts/               # Local helper scripts (planned)
├── test/integration/      # Integration tests (planned)
├── go.mod
└── README.md
```

## Roadmap

- [ ] **Milestone 1:** Single-node key-value database (gRPC API, WAL, in-memory index, recovery, CLI)
- [ ] **Milestone 2:** Consistent hashing, virtual nodes, and replication (`N`)
- [ ] **Milestone 3:** Quorums (`N`, `R`, `W`), sloppy quorum, and hinted handoff
- [ ] **Milestone 4:** Vector clocks, siblings, and conflict resolution
- [ ] **Milestone 5:** Read repair and Merkle-tree anti-entropy
- [ ] **Milestone 6:** Cluster membership, gossip protocol, and failure detection
- [ ] **Milestone 7:** Chaos testing and benchmarking
