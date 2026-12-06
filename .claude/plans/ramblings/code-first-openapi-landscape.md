# The code-first OpenAPI landscape, and where codescan sits in it

Date: 2026-08-17
Author: Claude (survey), Fred (framing and conclusions)

A survey prompted by a simple question: people keep confusing go-swagger with swaggo — what
*is* swaggo, what does it not do, and what does the rest of the field look like? The survey
part is below; Fred's reading of it is in [Conclusions](#conclusions), and the actionable
residue is in [What this means for codescan](#what-this-means-for-codescan).

## swaggo/swag, concretely

`swag` is a CLI that walks Go source with `go/ast`, reads `@`-prefixed comments above handler
functions, and emits `docs.go` + `swagger.json` + `swagger.yaml`. The generated `docs.go`
registers itself with a global registry that the companion middlewares (`gin-swagger`,
`echo-swagger`, `http-swagger`, `fiber-swagger`, …) serve as a Swagger UI endpoint. That last
part is most of why it is popular: the path from "I have a Gin app" to "I have a UI at
`/swagger/index.html`" is three lines and one `go generate`.

The annotation model is per-function and flat:

```go
// @Summary      Get an account
// @Tags         accounts
// @Param        id   path      int  true  "Account ID"
// @Success      200  {object}  model.Account
// @Failure      404  {object}  httputil.HTTPError
// @Router       /accounts/{id} [get]
func (c *Controller) ShowAccount(ctx *gin.Context) { ... }
```

Everything about a parameter lives on one line. Struct-level metadata comes from tags
(`example:`, `binding:"required"`, `swaggertype:"integer"`, `swaggerignore:"true"`), plus a
`.swaggo` file for global type overrides. Response composition is a stringly-typed
mini-language: `{object} Response{data=model.Account,total=int}`.

Status at the time of writing: **v1.16.6** (July 2026) is the stable line and is Swagger 2.0
only. **v2.0.0-rc5** (January 2026) is the OpenAPI 3.1 line and has been in RC for well over a
year. In practice swaggo is a Swagger 2.0 tool with a 3.1 branch people use at their own risk.

## The technical fault line: `go/ast` vs `go/types`

Not a matter of taste. `swag` parses files with `go/parser` and then does **its own name
resolution** — a hand-rolled package → file → type-name map, gated by `--parseDependency`
(off by default), `--parseDependencyLevel`, `--parseInternal`, `--parseVendor`, `--parseGoList`,
and a `--parseDepth 100` guard. It never type-checks. The consequences are a permanent stream
of issues:

- **Generics** are pattern-matched on AST shapes. `ast.IndexListExpr` handling is partial; the
  source still carries a ``TODO what if the type is not `any`, but a concrete one``.
  Instantiated generics across package boundaries are a known sore spot.
- **Aliases, embedding, promoted fields** across packages depend on whether the defining file
  happened to be parsed, which depends on the flags you passed.
- **Interface satisfaction** is not knowable at all — nothing can be seen to implement
  `encoding.TextMarshaler` or `json.Marshaler`, because that is a type-system question.
- **Constants / `iota`** are read as literal syntax, so `1 << 3`, rune literals and references
  to earlier members do not evaluate.
- **Build constraints, GOOS/GOARCH, workspaces** are handled inconsistently depending on parse
  mode.
- Failure is *soft*: an unresolved type degrades to `object` and the scan moves on.

codescan does the opposite at every one of those points: real package graph, type-checked,
questions asked of `go/types`. Everything in the "notable design decisions" list — enum values
from `types.Const.Val()`, `swagger:omit` resolving via `types.LookupFieldOrMethod`,
discriminator subtype discovery, TextMarshaler detection — is only expressible because the
types are real.

> **swaggo reads what the code *says*; codescan reads what the code *means*.**

## Where swaggo is genuinely ahead

1. **OpenAPI 3.x exists there and does not exist here.** RC or not. This is the single most
   common reason people pick swaggo over go-swagger.
2. **Onboarding.** One annotation block above the handler beats `swagger:route` + a
   `swagger:parameters` struct + a `swagger:response` struct. The triad is more expressive and
   more checkable — parameters are a *type*, so they are reusable — but it is three concepts
   before the first spec.
3. **Framework integrations ship the UI.** codescan produces a spec, which is the correct
   scope, but it makes serving somebody else's problem.
4. **Mindshare.** ~13k stars and the default Stack Overflow answer. The confusion with
   go-swagger is partly nominal (`swag` vs `go-openapi/swag` vs `swagger`) and partly that both
   are "comments → Swagger 2.0".
5. **`.swaggo` global type-override file.** Small, but codescan has no equivalent — no
   project-level "always render `decimal.Decimal` as `string/decimal`" knob. `cmd/internal/cliconf`
   now exists and could host one cheaply.

## Head to head

| | codescan | swaggo |
|---|---|---|
| Type resolution | full `go/types` | hand-rolled AST name map |
| Dependencies | real package graph, always | opt-in, depth-capped |
| Generics / aliases / embeds | type-driven | pattern-matched, partial |
| Polymorphism | `allOf` + discriminator + backwards subtype discovery | no real story |
| Enums | evaluated constants, typed from the declared type | textual const scan |
| Diagnostics | structured `OnDiagnostic`, codes + severities, never writes to stdout | log lines |
| Provenance | JSON pointer → source position | none |
| Overlay / prune / name reduction | `InputSpec`, `PruneUnusedModels`, name-identity ladder | none |
| Runs without a toolchain | yes (`ToolchainFreeLoader`, `FS`, WASM) | no |
| OpenAPI 3 | no | RC |

The diagnostics + provenance + toolchain-free-loader trio appears to be unique across every
language's code-first ecosystem. Nothing else surveyed can say "this `$ref` came from that
line", and nothing else can run the whole scan in a browser tab.

## Four poles, not two

The useful taxonomy is not spec-first vs code-first. It is **where the metadata lives** and
**what reads it**.

**1. Comments over source (static, out-of-band).** codescan/go-swagger, swaggo; `apispec`
(Python); historically `swagger-core`'s annotations. Property: works on *any* codebase,
including one that predates the tool and uses no framework. Cost: the metadata can lie, because
the compiler does not check comments.

**2. Types + tags/macros over source (static, in-band).** `tsoa` (walks the TypeScript
compiler's own AST over decorated controllers — the closest structural analogue to codescan in
another language), `utoipa` (Rust proc-macros, compile-time), Micronaut and Quarkus (build-time
AOT rather than Spring's runtime scan), NestJS's swagger plugin (a TS transformer). Property:
the compiler checks the metadata. Cost: you must write your API in the shape the tool wants.

**3. Runtime reflection over a registration API (in-band, program must run).** Where the energy
is:

- **Go:** [Huma](https://github.com/danielgtaylor/huma) — OpenAPI 3.1 + JSON Schema,
  router-agnostic (chi, `http.ServeMux`, adapters), validation and RFC 9457 errors, Go 1.25+,
  ~4.3k stars, very active. [Fuego](https://github.com/go-fuego/fuego) — same idea but it *is*
  the web framework; generates OpenAPI 3 from handler signatures, pluggable into Gin/Echo.
- **.NET:** Swashbuckle (runtime reflection over the ASP.NET model). Microsoft dropped it from
  the `dotnet new webapi` template in .NET 9 in favour of the built-in
  `Microsoft.AspNetCore.OpenApi`, which targets 3.1 and can emit at build time. Swashbuckle
  still ships (10.x, .NET 10) but is no longer the default; Scalar has largely replaced Swagger
  UI as the renderer. NSwag remains the doc+client option.
- **Python:** FastAPI; `drf-spectacular` for Django.
- **Java:** `springdoc-openapi`.

**4. A separate IDL compiles to OpenAPI.** protobuf + `grpc-gateway` / `protoc-gen-openapi`,
Google's `gnostic`, AWS Smithy, and **TypeSpec** (Microsoft) — the one to watch, being the first
credible attempt to make "author the API in a real language, emit OpenAPI *and* JSON Schema
*and* protobuf" the normal path. Goa sits oddly here: a Go DSL that is really design-first
wearing Go syntax.

Then the spec-first consumers, not competitors but definers of what our output must survive:
`oapi-codegen`, `ogen`, `kin-openapi`, pb33f's `libopenapi`, and go-swagger's own generator.

## Why Go's code-first story is fragmented

Python and TypeScript solved code-first by having a **canonical runtime schema object** —
pydantic, zod, Effect Schema. Validation and documentation are the same value, so the spec is a
free by-product and everyone converges on it.

Go has no such object. Struct tags are the nearest thing, and Huma is essentially the bet that
struct tags can be made to play pydantic's role.

go-swagger took the opposite bet and codescan is its modern form: **require nothing of the
program at all.** No framework, no registration, no runtime, not even a compiler on the machine.
Strictly harder — it is why the `go/types` work matters and why swaggo's shortcuts produce the
bug classes they do — but it is the only bet that documents a codebase nobody designed for
documentation. Most APIs that need a spec are exactly that kind of codebase.

## Conclusions

Fred's reading, which reframes the survey rather than just agreeing with it:

**It all comes down to OAI 3.x, and we are getting there.** Every differentiator in the table
above is version-agnostic infrastructure sitting under a 2.0-only emitter. The competitive gap
is one axis wide.

**The real limitation has always been the data model, not the scanner.** `go-openapi/spec` is
Swagger-2.0-shaped, and every consumer inherits that shape. This is the load-bearing constraint
for the *whole org*, not a codescan problem that codescan can solve on its own. The new internal
document model is the work that lifts it, and it is expected to carry OAI 3.x **and** validation.

**The comparison set is wrong if you compare spec generators.** go-openapi's ambition was never
"a spec generator" — it was a complete ecosystem: ser/deser, validation, middleware, a server
that serves the UI, codegen *and* spec-gen, each as an independent library that stands alone.
That makes the real peer set FastAPI + pydantic + starlette, ASP.NET + Swashbuckle/NSwag, Spring
+ springdoc — and, in Go, Huma and Fuego. Those fuse the layers into one framework; go-openapi
keeps them separable. The seam is exactly what lets codescan exist as a thing you can point at
someone else's codebase — and it is also why `go-openapi/spec`'s shape propagates to everyone.

**codescan's own limitation is that the grammar is not extensible.** The keyword tables are
compiled in. Third parties cannot add vocabulary, and neither can a future 3.x emitter without
editing the grammar package.

**The compass was set on the harder path, deliberately.** Reading the source instead of
requiring a runtime is more work per feature, permanently. It is also the only reason the
project has anything the reflection-based tools structurally cannot have — provenance,
diagnostics, toolchain-free operation, and the ability to document code that was never written
with us in mind.

## What this means for codescan

Three prerequisites gate OAI 3.x on the codescan side, in dependency order:

1. **The document model** — external to this repo, in progress; see the V-imodel track. Nothing
   here proceeds without it.
2. **The render layer** — decouple building from `go-openapi/spec` emission. Already designed:
   [`builder-renderer-separation.md`](./builder-renderer-separation.md) [design 🟡].
3. **An extensible grammar** — no plan yet. 3.x needs new vocabulary (`requestBody`, `content`,
   `callbacks`, `links`, `servers`, `oneOf`/`anyOf`), and a closed keyword table means every
   addition is a core edit. Worth deciding whether the tables become data (registerable
   keyword sets per dialect) before the 3.x work starts, or whether 3.x simply ships as a second
   compiled-in dialect and extensibility waits.

Smaller, independent of the above:

- A `.codescan.yaml` global type-override section, mirroring swaggo's `.swaggo` file. Cheap now
  that `cmd/internal/cliconf` exists.

## Sources

- [swaggo/swag](https://github.com/swaggo/swag) ·
  [releases](https://github.com/swaggo/swag/releases) ·
  [OpenAPI 3 issue #1898](https://github.com/swaggo/swag/issues/1898) ·
  [v2 install issue #1822](https://github.com/swaggo/swag/issues/1822) ·
  [generics issue #1213](https://github.com/swaggo/swag/issues/1213)
- [danielgtaylor/huma](https://github.com/danielgtaylor/huma) ·
  [go-fuego/fuego](https://github.com/go-fuego/fuego)
- [Applied Go — 4 tools for generating REST APIs](https://appliedgo.net/spotlight/4-tools-for-generating-rest-apis/)
- [Swashbuckle removal announcement (dotnet/aspnetcore #58103)](https://github.com/dotnet/aspnetcore/discussions/58103)
- [lukeautry/tsoa](https://github.com/lukeautry/tsoa)
