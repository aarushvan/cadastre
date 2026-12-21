# cadastre

[![CI](https://github.com/aarushvan/cadastre/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/aarushvan/cadastre/actions/workflows/ci.yml)

Cadastre indexes a local source tree and searches its declarations and
call graph. It runs offline, uses only the Go standard library, and exposes
the same index through a stdio MCP server.

![Indexing Go's net/http, searching it and listing the callers of readRequest](docs/demo.gif)

Indexing and searching Go's `net/http` package.

## Quickstart

Requires Go 1.23 or later.

```sh
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o cadastre .
./cadastre index .
./cadastre query BuildIndex --limit 5
./cadastre callers BuildIndex --depth 2
go test -race ./...
```

The Linux release binaries are statically linked. The macOS build uses
macOS system libraries with CGO disabled.

Release tags beginning with `v` produce `cadastre-darwin-arm64`,
`cadastre-linux-x86_64`, `cadastre-linux-arm64`, and `SHA256SUMS`.
Download them from the [releases page](https://github.com/aarushvan/cadastre/releases/latest).

## Use

Run these commands from a source checkout with `cadastre` on your PATH.

```sh
cadastre index .
cadastre index . --out .cadastre.idx --force --json
cadastre query "request decoder" --mode hybrid --limit 10
cadastre query "decodeRequest" --mode lexical --json
cadastre query "request decoder" --path internal/http --limit 5
cadastre query "decodeRequest" --mode graph
cadastre callers decodeRequest --depth 3
cadastre callers decodeRequest --callees --depth 2 --json
cadastre stats --json
cadastre mcp --index .cadastre.idx
```

The default index is `.cadastre.idx` in the current working directory.
`query`, `callers`, `stats`, and `mcp` accept `--index` to read another file.
Quote multiword queries. Use `--path` to return results from a repository-relative
file or directory. Use slash separators, for example `internal/http` or
`internal/http/server.go`. The filter applies before the result limit, and scores
still use the full index and graph. Graph traversal accepts a name, qualified name such
as `Worker.Run`, or exact ID such as `worker.go:42:Worker.Run`. If a name
matches several symbols, traversal starts from all of them. Trace depth zero
returns an empty traversal.

| Search mode | Ranking |
| --- | --- |
| `lexical` | BM25 over symbol names, bodies, and indexed documentation |
| `hybrid` | BM25 and exact-name matches, signed-int8 cosine, and one-hop graph signals |
| `graph` | Named and lexical seeds, their one-hop neighbors, and degree for matching nodes |

## Architecture

`extract.go` reads declarations and call sites. `index.go` handles the
source walk, incremental cache, search, and graph traversal. The CLI and
the stdio server in `mcp.go` use the same index and ranking functions.

The vectors are deterministic 128-dimensional signed int8 feature hashes.
Identifier components and character trigrams contribute signed counts,
which are absmax-quantized to the range -127 through 127.

Go declarations and call expressions are extracted with `go/parser` and
`go/ast`. Go edges resolve same-package functions, identifiable receiver
methods, and explicit imports inside the root Go module. Type inference and
dynamic dispatch can leave edges unresolved. TypeScript, TSX, JavaScript,
MJS, Python, Rust, C, C++, and headers use lexical extraction. Their edges are
best-effort name matches, and complex syntax or ambiguous names can leave
symbols or edges unresolved.

The walker honors basic root and nested `.gitignore` rules, including globs,
negation, and directory patterns. It skips `.git`, `node_modules`, `dist`,
`build`, `vendor`, symlinks, and binary files. The index is a single file with
a gzip-compressed JSON manifest followed by a gzip-compressed JSON payload.
Matching nanosecond mtimes and sizes reuse cached entries. A changed stamp
triggers a SHA-256 check before reparsing. A no-op reads the manifest and
source metadata, and leaves the index file untouched. Use `--force` when
source tools preserve both mtimes and sizes.

## MCP setup

Create the index with `cadastre index .` before starting the server. Replace
the binary and index paths in these examples with their absolute paths. The
server uses the index snapshot loaded at startup. Restart the MCP server
after re-indexing to pick up changes.

### Claude Code

Add this to `.mcp.json` at the project root. Approve the project-scoped
server if Claude Code asks.

```json
{
  "mcpServers": {
    "cadastre": {
      "type": "stdio",
      "command": "/usr/local/bin/cadastre",
      "args": ["mcp", "--index", "/home/me/project/.cadastre.idx"]
    }
  }
}
```

### Cursor

Use `.cursor/mcp.json` for the project or `~/.cursor/mcp.json` for your user
account.

```json
{
  "mcpServers": {
    "cadastre": {
      "type": "stdio",
      "command": "/usr/local/bin/cadastre",
      "args": ["mcp", "--index", "/home/me/project/.cadastre.idx"]
    }
  }
}
```

### Google Antigravity

In Antigravity IDE, open the MCP Store, select **Manage MCP Servers**, and
choose **View raw config**. Add the server to the `mcpServers` object in
`mcp_config.json`.

```json
{
  "mcpServers": {
    "cadastre": {
      "command": "/usr/local/bin/cadastre",
      "args": ["mcp", "--index", "/home/me/project/.cadastre.idx"]
    }
  }
}
```

| Tool | Arguments |
| --- | --- |
| `cadastre_search` | `query` (required), `mode` (default `hybrid`), `limit` (default `10`), `path` (optional file or directory) |
| `cadastre_callers` | `symbol` (required), `depth` (default `3`), `callees` (default `false`) |
| `cadastre_symbol` | `symbol` (required) |
| `cadastre_stats` | Empty object |

Results are JSON in MCP text content. The server speaks newline-delimited
JSON-RPC 2.0 and advertises MCP `2024-11-05`. Clients must support that
revision and send `notifications/initialized` before listing or calling tools.
Stdio messages are limited to 1 MiB on input.

For client settings, see [Claude Code][claude], [Cursor][cursor], and
[Google Antigravity][antigravity].

[claude]: https://code.claude.com/docs/en/mcp
[cursor]: https://cursor.com/docs/mcp
[antigravity]: https://antigravity.google/docs/ide-mcp

## Benchmark

```sh
go test -run '^$' -bench '^BenchmarkSearch$' -benchmem
```

Measured on an Apple M5 with Go 1.27.4 (`darwin/arm64`). Each query asks
for 10 results from a synthetic 10,000-symbol index. The scoped query
limits matches to one of the 10 packages.

| Mode | All packages (ns/op) | One package (ns/op) | B/op | Allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Lexical | 323,786 | 67,246 | 92,576 | 7 |
| Hybrid | 1,301,641 | 187,547 | 256,416 | 9 |
| Graph | 350,886 | 89,545 | 256,416 | 9 |

## License

Choose [MIT](LICENSE-MIT) or [Apache-2.0](LICENSE-APACHE).
