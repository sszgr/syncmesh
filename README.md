# SyncMesh

**English** | [中文](./README.zh-CN.md)

SyncMesh is a serverless, multi-master CLI for explicit file synchronization between manually configured trusted peers.

SyncMesh is a multi-master, manually configured, serverless file synchronization tool (Phase 1: CLI).

It is designed for small trusted environments where peers are known in advance and synchronization behavior must be explicit and predictable.

## Highlights

- Multi-master sync, no central coordinator
- Add/modify/delete propagation
- Tombstone-based delete sync (`Deleted=true`)
- Conflict detection with interactive CLI resolution
- Repeatable sync (idempotent behavior)
- Lightweight HTTP protocol (`/index`, `/file`, `/delete`)
- Retry + exponential backoff for transient network failures
- `status` and `sync --dry-run` planning modes
- Optional bearer-token authentication

## Current Scope (Phase 1)

Implemented:

- Manual peer configuration
- File-level snapshot + diff
- Basic state machine (`Idle -> Scanning -> Diffing -> Conflict -> Syncing -> UpdateIndex -> Idle`)
- Two-node and multi-peer sync workflows

Not implemented in this phase:

- Auto peer discovery
- GUI
- Rename detection (treated as delete + add)
- File history/version browsing
- Block-level delta sync
- Permission/ACL synchronization
- Distributed consensus algorithms
- Transport encryption (TLS)

## Installation

Requirements:

- Go 1.21+

Build from source:

```bash
go build -o syncmesh ./cmd/syncmesh
```

Or with Makefile:

```bash
make build
```

## Quick Start

Run two nodes in separate directories/hosts.

Node A:

```bash
mkdir nodeA && cd nodeA
syncmesh init
syncmesh config set-token my-shared-token
syncmesh peer add nodeB 127.0.0.1:9001
syncmesh serve --addr :9000
```

Node B:

```bash
mkdir nodeB && cd nodeB
syncmesh init
syncmesh config set-token my-shared-token
syncmesh peer add nodeA 127.0.0.1:9000
syncmesh serve --addr :9001
```

Then run sync from either side:

```bash
syncmesh sync
```

## Authentication

When configured, requests must include:

```http
Authorization: Bearer <token>
```

Token precedence:

1. `--auth-token`
2. `SYNCMESH_AUTH_TOKEN`
3. `.sync/config.json` (`auth_token`)

Useful commands:

```bash
syncmesh config set-token <token>
syncmesh config show
```

## Commands

- `syncmesh init`
- `syncmesh peer add <name> <addr>`
- `syncmesh peer remove <name>`
- `syncmesh peer list`
- `syncmesh config set-token <token>`
- `syncmesh config show`
- `syncmesh serve [--addr :9000] [--read-only] [--auth-token token]`
- `syncmesh sync [--dry-run] [--peer name1,name2] [--verbose] [--auth-token token]`
- `syncmesh status [--peer name1,name2] [--verbose] [--auth-token token]`

Examples:

```bash
syncmesh status
syncmesh sync --dry-run --peer nodeB --verbose
syncmesh serve --addr :9001 --read-only
```

## Data Layout

`syncmesh init` creates:

```text
.sync/
  node_id
  index.json
  peers.json
  config.json
```

## Development

Run tests:

```bash
go test ./...
```

Or:

```bash
make test
```

Useful targets:

- `make fmt`
- `make vet`
- `make build`
- `make build-cross`

## Security Notes

- Phase 1 uses plain HTTP and bearer token authentication.
- There is no built-in TLS yet.
- Use only in trusted/private networks or behind a secure tunnel/reverse proxy.

## Roadmap

Planned follow-up work:

- Encrypted transport (TLS)
- Better auth model (key rotation / per-peer credentials)
- Improved conflict UX and non-interactive policies
- Optional incremental transfer optimizations

## Contributing

Issues and pull requests are welcome.

If you plan a large change, open an issue first to discuss scope and design.

## License

Apache License 2.0. See [LICENSE](./LICENSE).
