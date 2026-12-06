---
title: Token-level YAML positions (go-openapi/go-yaml)
stream: 11
origin: i
status: in-progress
release: v0.38
issues: []
prev: "§3.1"
---

> [!NOTE]
> Last revision: 2026-12-06 — library swap done (go-openapi/go-yaml v0.0.3); diagnostics and LSP wiring still open.

# Token-level YAML positions (go-openapi/go-yaml)

**Status:** ⏳ in progress · LSP prerequisite (Stream 11).

**Origin.** Architecture §5.1 / A.4; flagged 2026-04-21 during P2.5.

**Scope.** `internal/parsers/yaml/` used to wrap `go.yaml.in/yaml/v3`, which gives coarse line/column in errors only.
If LSP wants to highlight the *specific* key inside a 20-line embedded YAML block, that library is insufficient. The
plan was a POC of `goccy/go-yaml`, which exposes a token-level lexer.

## Trajectory

1. ✅ Pick the library — `goccy/go-yaml` forked as `go-openapi/go-yaml` (the POC step is moot: the fork *is* the
   comparison, and it now passes the YAML test suite far better than either incumbent).
2. ✅ Move every codescan YAML reader to it (2026-12-06).
3. 📝 Duplicate-key diagnostic (`CodeDuplicateMappingKey`).
4. 📝 Per-key positions for YAML sub-block diagnostics (LSP `L-yaml`).
5. 📝 Per-entry positions on `extensions:` (README §quirks-open of `internal/parsers/yaml`).

## Actions

1. 📝 **Duplicate-key diagnostic.** Every repeat is now recorded with its position in `ast.MappingNode.Duplicates`
   (go-yaml marks each `Allowed` under `parser.WithAllowDuplicateMapKey`). Emit `CodeDuplicateMappingKey` carrying
   the line:col of both occurrences, relative to the body, offset by the annotation's position.
   - 🔍 Collect them in the same pass as the conversion: `codec.ToJSON` takes parser options, and
     `parser.WithOnComplete` hands over each finished node. Check that `ToJSON` honours `onComplete` before
     relying on it (it is marked experimental); otherwise a second `parser.ParseBytes` on bodies is cheap.
   - Re-check the Q28 witness fixture (`testdata/enhancements/meta-securitydefs-duplicate-keys/`).
   - **Semantics changed:** a repeated key now keeps its **first** value (Fred, 2026-12-06), because `ToJSON`
     streams members and cannot keep the last. The old text here said "last-wins stays" — superseded.
2. 📝 **YAML 1.1 key resolution warning** [♥️]. Bodies resolve as YAML 1.1 (Fred, 2026-12-06), so `y:` / `no:` /
   `on:` keys become `"true"` / `"false"`. A diagnostic on a plain key that resolves to a bool would catch the
   Norway problem in a schema with `x` / `y` properties. Same position plumbing as action 1.
3. 📝 **LSP `L-yaml`** — map go-yaml `token.Position` inside a body to the Go source position. Pairs with
   [column-precision-unicode](column-precision-unicode.md).

## Achievements

### 2026-12-06 — library swap ⭐⭐

- ✅ `internal/parsers/yaml`, `security.Parse`, `cmd/internal/cliconf`, genspec YAML output, the TUI YAML view and
  the integration test helper all moved to `go-openapi/go-yaml` v0.0.3 (`6d371ea`). `go.yaml.in/yaml/v3` and
  `swag/yamlutils` are now indirect only (pulled by `go-openapi/spec`).
- ✅ Annotation bodies: YAML 1.1 resolution (`WithYAMLVersion(YAML11)`, bare `<<` merges), duplicate keys allowed,
  keys as text; a body opened with `%YAML 1.2` resolves as 1.2.
- ✅ `.codescan.yaml`: strict YAML 1.2 — repeated key is an error, `<<` is an ordinary key.
- ✅ YAML output (genspec `-output x.yaml`, TUI view) via `yaml.FromJSON`: keys keep the JSON order, no more
  alphabetical sort.
- ✅ ⚡ Bodies converted with `codec.ToJSON`, no Go value in between (`e5580f2`): ~2× faster, 5 KB vs 98 KB allocated
  per operation body. Repeated keys: first wins.
- ✅ 🏁 Profile-test sample symbols moved off yaml.v3 (`a1f0602`); a profiled scan shows the go-yaml frames.
- Golden specs: only the securitydefs fixture's description text changed (it describes the duplicate-key rule).
- Not yet done: nothing reports a duplicate key or its position. That was the point of the item, so it stays ⏳.

## When to revisit

Actions 1–2 can ship any time: they need no LSP. Action 3 waits for the LSP server.
