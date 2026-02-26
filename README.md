# Redis Go

An in-memory key-value store built from scratch in Go — designed to learn and demonstrate how Redis works under the hood.

This project implements the core mechanics of Redis: the **RESP wire protocol**, **I/O multiplexing**, **key expiry**, **LRU eviction**, and a range of **data structures** (Dict, Set, Sorted Set, Bloom Filter, Count-Min Sketch). It is fully compatible with `redis-cli` and any standard Redis client.

---

## Why This Project?

Building Redis from scratch is one of the best ways to deeply understand:

- How a TCP server handles thousands of concurrent connections efficiently
- How the RESP (Redis Serialization Protocol) works
- How `epoll` (Linux) and `kqueue` (macOS) enable non-blocking I/O multiplexing
- How probabilistic data structures like Bloom Filters and Count-Min Sketches work
- How Redis manages memory through key eviction and expiry

---

## Architecture Overview

```
┌───────────────────────────────────────────────────────────┐
│                        Client                             │
│               (redis-cli / any RESP client)               │
└─────────────────────────┬─────────────────────────────────┘
                          │ TCP :3000 (RESP Protocol)
┌─────────────────────────▼─────────────────────────────────┐
│                     Server Layer                          │
│  ┌─────────────────────────────────────────────────────┐  │
│  │            I/O Multiplexer (epoll / kqueue)         │  │
│  │  - Monitors all client file descriptors             │  │
│  │  - Single goroutine handles N connections           │  │
│  │  - Active expire cycle runs every 100ms             │  │
│  └──────────────────────┬──────────────────────────────┘  │
└─────────────────────────┼─────────────────────────────────┘
                          │
┌─────────────────────────▼─────────────────────────────────┐
│                      Core Layer                           │
│  ┌──────────────┐  ┌──────────────┐  ┌────────────────┐   │
│  │  RESP Parser │  │   Executor   │  │  Expire Engine │   │
│  │  (Decode /   │  │  (Routes cmd │  │  (Lazy + Active│   │
│  │   Encode)    │  │   to handler)│  │   deletion)    │   │
│  └──────────────┘  └──────────────┘  └────────────────┘   │
└─────────────────────────┬─────────────────────────────────┘
                          │
┌─────────────────────────▼─────────────────────────────────┐
│                  Data Structure Layer                     │
│  ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌─────────────┐   │
│  │   Dict   │ │  Simple  │ │  ZSet    │ │    Bloom    │   │
│  │ (HashMap │ │   Set    │ │(Skiplist │ │   Filter    │   │
│  │ + Expiry)│ │          │ │ + Dict)  │ │             │   │
│  └──────────┘ └──────────┘ └──────────┘ └─────────────┘   │
│  ┌──────────────────────────────────────────────────────┐ │
│  │              Count-Min Sketch (CMS)                  │ │
│  └──────────────────────────────────────────────────────┘ │
└───────────────────────────────────────────────────────────┘
```

---

## Key Design Decisions

### 1. I/O Multiplexing (Not Thread-Per-Connection)

Most beginner TCP servers spawn a new goroutine for every connection. This project uses **I/O multiplexing** — one event loop watching all connections — which is how real Redis works.

| Model | How it works | Tradeoff |
|---|---|---|
| Thread-per-connection | 1 goroutine per client | Simple, but high memory under load |
| Thread pool | Fixed pool of worker goroutines | Better resource control |
| **I/O Multiplexing** | 1 goroutine, OS-level event notifications | Handles 20k+ connections with minimal overhead |

See `examples/threadperconnection.go` and `examples/theadpool.go` for the other two models as comparison.

The server uses:
- **`epoll`** on Linux (`internal/core/io_multiplexing/epoll_linux.go`)
- **`kqueue`** on macOS (`internal/core/io_multiplexing/kqueue_macos.go`)

Both are abstracted behind a single `IOMultiplexer` interface using Go build tags, so the same code compiles on both platforms.

```go
type IOMultiplexer interface {
    Monitor(event Event) error   // register an fd to watch
    Wait() ([]Event, error)      // block until events arrive
    Close() error
}
```

### 2. RESP Protocol

All client communication uses RESP (REdis Serialization Protocol) — the same protocol real Redis uses. This means any standard `redis-cli` or Redis client library works out of the box.

```
Client sends:   *3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n
Server replies: +OK\r\n

Client sends:   *2\r\n$3\r\nGET\r\n$3\r\nfoo\r\n
Server replies: $3\r\nbar\r\n
```

RESP type prefixes:
- `+` Simple string  (`+OK\r\n`)
- `-` Error          (`-ERR message\r\n`)
- `:` Integer        (`:42\r\n`)
- `$` Bulk string    (`$5\r\nhello\r\n`)
- `*` Array          (`*2\r\n...`)

### 3. Key Expiry (Two-Phase Strategy)

Expiry works exactly like Redis — two complementary strategies:

**Lazy deletion** — check expiry only when the key is accessed:
```go
func (d *Dict) Get(key string) *Obj {
    value := d.dictStore[key]
    if value != nil && d.HasExpired(key) {
        d.Del(key)
        return nil
    }
    return value
}
```

**Active deletion** — periodically scan and delete expired keys (every 100ms, sample 20 keys, repeat if >10% expired):
```go
const ActiveExpireFrequency = 100 * time.Millisecond
const ActiveExpireSampleSize = 20
const ActiveExpireThreshold = 0.1
```

### 4. Key Eviction

When the store reaches `EvictionMaxKeyNumber`, it evicts keys before inserting new ones. Two policies are supported:

- `allkeys-random` — randomly evict a percentage of keys
- `allkeys-lru` — evict least-recently-used keys via an **eviction pool** (a small sorted pool of candidate keys sampled from the store, similar to Redis's approximated LRU)

### 5. Sorted Set via Skiplist

`ZADD`/`ZRANK`/`ZSCORE` are backed by a **Skiplist** — a probabilistic data structure that gives O(log n) insertion, deletion, and rank lookup, while being simpler to implement than a balanced BST.

The skiplist maintains a `backward` pointer and per-level `span` values, enabling O(log n) rank computation — a technique directly borrowed from Redis's source.

A **B+ Tree** implementation also exists in `internal/data_structure/bplustree.go` and `zset_bplustree.go` as an alternative backing structure.

### 6. Bloom Filter

Space-efficient probabilistic set membership test. Never produces false negatives; may produce false positives (tunable via error rate).

Uses **MurmurHash3** (128-bit, with double-hashing to generate `k` independent hash positions):
```
hash_i = (h_a + h_b * i) % bits
```
Optimal parameters computed automatically:
- `bits = |entries * ln(errRate)| / ln(2)²`
- `k (hashes) = (bits/entries) * ln(2)`

### 7. Count-Min Sketch (CMS)

A probabilistic frequency counter. Uses a `depth × width` counter matrix with independent hash functions per row. The estimated count for an item is the **minimum** across all rows, which bounds the overestimation error.

Dimensions can be set directly (`CMS.INITBYDIM`) or derived from error/probability requirements (`CMS.INITBYPROB`):
- `width = ceil(2 / errRate)`
- `depth = ceil(log(probability) / log(0.5))`

### 8. Graceful Shutdown

The server captures `SIGTERM`/`SIGINT` and waits for the event loop to finish its current batch before exiting. An atomic `serverStatus` flag coordinates between the event loop goroutine and the signal handler goroutine.

---

## Getting Started

**Requirements:** Go 1.24+

```bash
git clone https://github.com/your-username/redis-go.git
cd redis-go
go run cmd/main.go
```

The server starts on TCP port **3000**.

Connect with `redis-cli`:

```bash
redis-cli -p 3000
```

---

## Supported Commands

### Key / String

| Command | Syntax | Description |
|---|---|---|
| `PING` | `PING [message]` | Health check |
| `SET` | `SET key value [EX seconds]` | Set a key with optional TTL |
| `GET` | `GET key` | Get value by key |
| `TTL` | `TTL key` | Remaining TTL in seconds (-1 = no expiry, -2 = not found) |
| `INFO` | `INFO` | Keyspace stats (key count, expires, avg TTL) |

### Set

| Command | Syntax | Description |
|---|---|---|
| `SADD` | `SADD key member [member ...]` | Add members to a set |
| `SREM` | `SREM key member [member ...]` | Remove members from a set |
| `SMEMBERS` | `SMEMBERS key` | List all members |
| `SISMEMBER` | `SISMEMBER key member` | Check membership |

### Sorted Set

| Command | Syntax | Description |
|---|---|---|
| `ZADD` | `ZADD key score member [score member ...]` | Add members with scores |
| `ZSCORE` | `ZSCORE key member` | Get score of a member |
| `ZRANK` | `ZRANK key member` | Get 0-based rank (ascending order) |

### Count-Min Sketch

| Command | Syntax | Description |
|---|---|---|
| `CMS.INITBYDIM` | `CMS.INITBYDIM key width depth` | Create a CMS with explicit dimensions |
| `CMS.INITBYPROB` | `CMS.INITBYPROB key errRate probability` | Create a CMS from error bounds |
| `CMS.INCRBY` | `CMS.INCRBY key item count [item count ...]` | Increment item frequency |
| `CMS.QUERY` | `CMS.QUERY key item [item ...]` | Query estimated frequency |

### Bloom Filter

| Command | Syntax | Description |
|---|---|---|
| `BF.RESERVE` | `BF.RESERVE key errRate capacity` | Create a Bloom filter with target false-positive rate |
| `BF.MADD` | `BF.MADD key item [item ...]` | Add items to the filter |
| `BF.EXISTS` | `BF.EXISTS key item` | Test membership (0 = definitely not present, 1 = probably present) |

---

## Usage Examples

```bash
# Basic key-value with TTL
127.0.0.1:3000> SET session:abc token123 EX 3600
OK
127.0.0.1:3000> GET session:abc
"token123"
127.0.0.1:3000> TTL session:abc
(integer) 3599

# Set operations
127.0.0.1:3000> SADD online:users alice bob charlie
(integer) 3
127.0.0.1:3000> SISMEMBER online:users alice
(integer) 1
127.0.0.1:3000> SMEMBERS online:users
1) "alice"
2) "bob"
3) "charlie"

# Sorted set - leaderboard
127.0.0.1:3000> ZADD leaderboard 1500 alice 2300 bob 980 charlie
(integer) 3
127.0.0.1:3000> ZSCORE leaderboard bob
"2300.000000"
127.0.0.1:3000> ZRANK leaderboard alice
(integer) 1

# Count-Min Sketch - frequency tracking
127.0.0.1:3000> CMS.INITBYPROB pageviews 0.001 0.99
OK
127.0.0.1:3000> CMS.INCRBY pageviews /home 10 /about 3
1) (integer) 10
2) (integer) 3
127.0.0.1:3000> CMS.QUERY pageviews /home /about
1) (integer) 10
2) (integer) 3

# Bloom Filter - deduplication
127.0.0.1:3000> BF.RESERVE seen:emails 0.01 100000
OK
127.0.0.1:3000> BF.MADD seen:emails user@example.com admin@test.com
1) (integer) 1
2) (integer) 1
127.0.0.1:3000> BF.EXISTS seen:emails user@example.com
(integer) 1
127.0.0.1:3000> BF.EXISTS seen:emails unknown@mail.com
(integer) 0
```

---

## Project Structure

```
redis-go/
├── cmd/
│   └── main.go                        # Entry point — starts server, handles signals
├── examples/
│   ├── threadperconnection.go          # Model A: goroutine per connection
│   └── theadpool.go                    # Model B: fixed worker pool
├── internal/
│   ├── config/
│   │   └── config.go                   # Server configuration (port, eviction policy, etc.)
│   ├── constant/
│   │   └── constant.go                 # Pre-encoded RESP constants (OK, NIL, etc.)
│   ├── core/
│   │   ├── command.go                  # Command struct definition
│   │   ├── commands.go                 # PING handler
│   │   ├── commands_dict.go            # SET, GET, TTL, INFO handlers
│   │   ├── commands_set.go             # SADD, SREM, SMEMBERS, SISMEMBER handlers
│   │   ├── commands_zset.go            # ZADD, ZSCORE, ZRANK handlers
│   │   ├── commands_cms.go             # CMS.* handlers
│   │   ├── commands_bloom.go           # BF.* handlers
│   │   ├── executor.go                 # Command router → handler dispatch
│   │   ├── expire.go                   # Active expiry cycle
│   │   ├── resp.go                     # RESP encode / decode
│   │   ├── resp_test.go
│   │   ├── storage.go                  # Global store initialization
│   │   └── io_multiplexing/
│   │       ├── io_multiplexing.go      # IOMultiplexer interface
│   │       ├── epoll_linux.go          # epoll implementation (Linux)
│   │       ├── kqueue_macos.go         # kqueue implementation (macOS)
│   │       ├── type_linux.go           # Event conversion (Linux)
│   │       └── type_macos.go           # Event conversion (macOS)
│   ├── data_structure/
│   │   ├── dict.go                     # HashMap with expiry + LRU tracking
│   │   ├── eviction_pool.go            # LRU eviction pool
│   │   ├── stats.go                    # Keyspace statistics
│   │   ├── simple_set.go               # Hash set
│   │   ├── skiplist.go                 # Skiplist (core data structure for ZSet)
│   │   ├── zset_skiplist.go            # Sorted set backed by skiplist
│   │   ├── bplustree.go                # B+ Tree implementation
│   │   ├── zset_bplustree.go           # Sorted set backed by B+ tree
│   │   ├── bloom.go                    # Bloom filter (MurmurHash3)
│   │   └── cms.go                      # Count-Min Sketch
│   └── server/
│       └── server.go                   # I/O multiplexing event loop + signal handler
└── go.mod
```

---

## Configuration

All configuration lives in `internal/config/config.go`:

| Variable | Default | Description |
|---|---|---|
| `Port` | `:3000` | TCP listen port |
| `MaxConnection` | `20000` | Max file descriptors monitored |
| `EvictionMaxKeyNumber` | `10` | Max keys in Dict before eviction triggers |
| `EvictionPolicy` | `allkeys-random` | `allkeys-random` or `allkeys-lru` |
| `EvictionRation` | `0.1` | Fraction of keys to evict (10%) |
| `EpoolMaxSize` | `16` | Max candidates in LRU eviction pool |
| `EpoolLruSampleSize` | `5` | Keys sampled per LRU pool population |

---

## Running Tests

```bash
go test ./...
```

Tests cover RESP encoding/decoding, Bloom filter correctness, CMS frequency estimation, and Skiplist operations.

---

## Comparison with Real Redis

| Feature | redis-go | Redis |
|---|---|---|
| RESP protocol | Yes | Yes |
| I/O multiplexing | epoll / kqueue | epoll / kqueue / select |
| Lazy key expiry | Yes | Yes |
| Active key expiry | Yes (sampled) | Yes (sampled) |
| LRU eviction | Approximated pool | Approximated pool |
| Sorted Set | Skiplist + Dict | Skiplist + Dict |
| Bloom Filter | Yes | RedisBloom module |
| Count-Min Sketch | Yes | RedisBloom module |
| Persistence (RDB/AOF) | No | Yes |
| Replication | No | Yes |
| Cluster | No | Yes |

---

## Dependencies

- [`github.com/spaolacci/murmur3`](https://github.com/spaolacci/murmur3) — MurmurHash3 for Bloom Filter and Count-Min Sketch
