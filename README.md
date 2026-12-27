# go-redis-clone

A Redis-inspired in-memory key-value server written in Go. Built to explore TCP networking, RESP, backend server design, and concurrent fundamentals. This project was built from scratch, while using AI for code review.

![Status](https://github.com/DavidMWeaver4/go-redis-clone/actions/workflows/ci.yml/badge.svg)

>Project started on 2026/August/02

## Tech Stack

- Go 1.26.12
- TCP networking
- RESP
- sync.RWMutex
- bufio
- Skip lists
- File I/O
- Unit testing
- race detector
- go vet
- Staticcheck
- GitHub Actions



## Features
- TCP server
- Concurrent client handling
- Graceful shutdown
- Transactions with MULTI, EXEC, and DISCARD
- In-memory key-value storage
- Thread safe storage using sync.RWMutex
- String, integer, list, hash, and sorted set data types
- Sorted sets backed by a skip list
- RESP encoding / decoding
- Append-only file persistence
- AOF replay during server startup
- BGREWRITEAOF rewrites the append-only file in the background
- Redis like responses
- Unit testing on protocol, server, persistence, and storage layers
- Key expiration (lazy and active)
- Race detection
- Automated CI

## Performance & Benchmarks

Benchmarked against official Redis on Apple Silicon under identical workloads (100,000 requests per test via `redis-benchmark`):

| Concurrency | Command | Official Redis (C) | Custom Go Engine | Relative Throughput |
| :--- | :--- | :--- | :--- | :--- |
| 100 clients | `GET` | 134k req/s (p50: 0.33ms) | 85k req/s (p50: 0.64ms) | **64%** |
| 100 clients | `SET` | 151k req/s (p50: 0.32ms) | 74k req/s (p50: 1.30ms) | **49%** |
| 200 clients | `GET` | 141k req/s (p50: 0.63ms) | 81k req/s (p50: 1.27ms) | **57%** |
| 200 clients | `SET` | 139k req/s (p50: 0.63ms) | 79k req/s (p50: 2.10ms) | **57%** |

### Performance Analysis
- **Why Redis (C) leads:** Single-threaded event loop design avoids mutex lock contention, manual heap management eliminates GC cycles, and buffer recycling minimizes memory churn.
- **Why Go performs well:** Go's runtime network poller (`netpoll`) and lightweight goroutines scale smoothly across cores, sustaining ~80,000 req/sec even as concurrency doubles from 100 to 200 clients.

### Test Reproduction
```bash
# Start server
go run ./cmd/server

# Run benchmark in another terminal
redis-benchmark -p 6379 -c 200 -n 100000 -t get,set -q
```
## Architecture 
```
Client
  │
  ▼
TCP Connection
  │
  ▼
RESP Reader
  │
  ▼
Command Execution
  │
  ├──────────────► AOF Persistence ──────► AOF File
  │
  ▼
Store
  ├── Strings
  ├── Lists
  ├── Hashes
  └── Sorted Sets
        │
        ▼
     Skip List
  │
  ▼
RESP Writer
  │
  ▼
Client
```

The server separates protocol handling, command execution, persistence, and data storage so that each layer can be tested and refactored independently 

## Implemented Commands
### Core Commands
- PING
-	SET
-	GET
-	DEL
- BGREWRITEAOF
### Expiration/Key Management
-	EXISTS
- TTL
-	EXPIRE
-	PERSIST
Keys use both lazy expiration on access and active expiration.
### Integer Commands
-	INCR
-	DECR
-	INCRBY
- DECRBY
Integer operations include validation and overflow/underflow handling
### String Commands
-	APPEND
-	STRLEN
-	SETNX
-	MGET
-	MSET
### List Commands
-	LPUSH
-	RPUSH
-	LPOP
-	RPOP
-	LLEN
-	LRANGE
-	LINDEX
-	LSET
-	LTRIM
### Hash Commands
- HSET
- HGET
- HDEL
- HEXISTS
- HLEN
- HGETALL
### Sorted Set Commands
- ZADD
- ZSCORE
- ZCARD
- ZREM
- ZRANGE
- ZRANK
- ZINCRBY
- ZRANGEBYSCORE

Sorted sets use a skip list to maintain members ordered by score and support efficient ordered traversal
### Transactions
- MULTI
- EXEC
- DISCARD
Commands issued after MULTI are queued for execution by EXEC. DISCARD clears the queued commands without execution.
## RESP
Supported RESP values
- Simple strings
- Errors
- Integers
- Bulk strings
- Arrays
- Null Bulk strings
- Null Arrays
## Persistence
The server currently uses an Append-Only File for persistence
Write commands which are encoded using RESP and appended to the AOF.
It also features a background rewrite of the AOF
On startup:
AOF File
   ↓
RESP Reader
   ↓
Replay
   ↓
Server Store
The AOF implementation supports three fsync policies:

always — fsync after every write
everysec — fsync approximately once per second
no — rely on the operating system to flush writes

The default policy is everysec.

The persistence layer also detects asynchronous fsync failures. Once detected, persistence is flagged and becomes unavailable, any later write command requests are rejected because they cannot be safely stored. 

## Concurrency
The store layer uses `sync.RWMutex` to protect shared in-memory state while allowing concurrent reads. A read such as `GET` takes `RLock` on the fast path. If it finds an expired key, it releases the read lock and deletes the key in a separate write-locked step that re-checks expiration before deleting. That keeps normal reads concurrent while still lazily removing expired keys on access (in addition to the active expiration sweep).

## Limitations and Compatibility

This is a from-scratch implementation of a Redis-compatible subset, not a drop-in replacement. The implemented surface is the 44 commands listed above.

### Protocol
- RESP2 only. RESP3-only types and server-initiated pushes are not supported.
- No `HELLO`, `CLIENT`, `SELECT`, `COMMAND`, `INFO`, `CONFIG`, `SCAN`, or `AUTH` commands.
- One database only; there is no `SELECT` for multiple keyspaces.
- No authentication, ACLs, TLS, or connection limits.
- Clients that send `HELLO` or `CLIENT SETINFO` on connect (for example `go-redis`) must be configured for RESP2 and to skip those handshakes.

### Command subset
- `SET` accepts only `SET key value [EX seconds]`; `NX`, `XX`, `PX`, `GET`, and `KEEPTTL` are not implemented.
- Expiration supports `TTL`, `EXPIRE key seconds`, and `PERSIST`; `PTTL`, `PEXPIRE`, `EXPIREAT`, and the `NX`/`XX`/`GT`/`LT` options are not implemented.
- Sorted sets implement the 8 commands listed above; there is no `ZREMRANGEBYSCORE`, `ZCOUNT`, `ZPOPMIN`, or lexicographic range support.
- Lists, hashes, and strings implement only the commands listed above; for example `BLPOP`, `RPOPLPUSH`, `HINCRBY`, `HKEYS`, `GETSET`, and `GETDEL` are not implemented.
- Transactions support `MULTI`, `EXEC`, and `DISCARD`; there is no `WATCH`.
- No Pub/Sub, streams, Lua scripting, keyspace notifications, or blocking commands.

### Data and persistence
- Single node only: no replication, clustering, failover, or Sentinel support.
- Data lives entirely in memory. There is no `maxmemory` setting, eviction policy (`LRU`/`LFU`), or RDB snapshotting (`SAVE`/`BGSAVE`); persistence is AOF only.
- With the default `everysec` fsync policy, a crash can lose up to about one second of acknowledged writes. Use `always` when that is unacceptable.
- The store is protected by a single `sync.RWMutex`; throughput is bounded by contention on that one lock.
- Configuration is a set of constants in `cmd/server/config.go`; there is no config file, CLI flags, or `CONFIG` command.

## Testing

- Unit tests for protocol, store, and command layers
- Race detector
- go vet
- staticcheck
- Automated CI

Run the complete local check with:
```
make check
```
make check runs:
- fmt-check
- go vet
- staticcheck
- gosec
- Vulnerability scan: (queries the Go vulnerability database; needs network)
- go test -race

Or run the test suite directly:
```
go test ./...
```
Race testing:
```
go test -race ./...
```
Generate Coverage:
```
make test-race-cover
```

## Project Tree
```
.
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── persistence/
│   │   ├── aof.go
│   │   ├── aof_replay.go
│   │   └── ...
│   ├── protocol/
│   │   ├── resp_reader.go
│   │   ├── resp_writer.go
│   │   ├── value.go
│   │   └── ...
│   ├── server/
│   │   ├── commands.go
│   │   ├── transactions.go
│   │   └── ...
│   └── store/
│       ├── store.go
│       ├── store_strings.go
│       ├── store_lists.go
│       ├── store_hashes.go
│       ├── zset.go
│       ├── store_expirations.go
│       └── skiplist/
├── Makefile
├── README.md
├── go.mod
└── mise.toml
```
## Running

Start the server with:
```
make run
```
Build the server with:
```
make build
```


> README last updated on 2026/December/27
