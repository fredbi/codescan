> [!NOTE]
> Last revision: 2026-08-17 (opened — **shaping, not building**; D1 split and half-answered, D2b / D5b added)

# Internal document model (Stream 8 · `V-imodel`) — the v0.37.x pillar

## Summary

Put an internal representation between the builders and the output, so codescan stops writing
`go-openapi/spec` structs directly. This is the **largest internal change the project has attempted**,
and it is the single hard gate for OAI v3 (Stream 10): without it, codescan cannot render into a v3
shape at all.

Two things it buys, in order of how sure we are of them:

1. **The `spec` dependency leaves the core.** Only a renderer imports it. The scanner and builders stop
   caring which spec library, or which version of it, exists downstream.
2. **One scan, many outputs.** OAI 2.0 and 3.x from the same build; and, if we ever want it, protobuf /
   JSON Schema / markdown as renderers rather than as forks.

This document is **shaping**. It has no task list and should not grow one until §Decisions is settled.
Fred's standing preference applies with full force here: clear domain modelling before implementation,
type design iterated across rounds, and a real debate before committing to the architecture.

## Context

### Where the material already is

- `ramblings/builder-renderer-separation.md` (2026-03-25) — the **primary source**. Contains the
  build-vs-render argument, a full IR sketch (`Model` / `Field` / `TypeRef` / `Validations` /
  `Operation` / `Parameter` / `Response` / `SourcePos`), the renderer interface, an IR→format mapping
  table for OAI 2.0 / 3.1 / protobuf, five stated risks with mitigations, and — importantly — a later
  *revision* section that repositions the IR against the go-openapi **JSON Document** core.
- `ramblings/index-builder-statefulness.md` (2026-03-25) — the discovery machinery this work also
  retires. See §Stateless discovery.
- `archive/pull-based-builder.md` — `SchemaCache` and the per-package declaration index, parked. The cache is
  not a separate idea from the IR; it is where the IR graph gets built once instead of per reference.
- `ramblings/vision.md` — the original v2 framing, superseded for *packaging* only.

### What has changed since the ramblings were written

Five months of work moved the ground under them, all of it favourably:

- The **package split** (Stream 1) and the **golden suite** (Stream 2) exist. The rambling's "testing
  simplifies dramatically" argument is now measurable against something.
- The **grammar parser** (Stream 3) replaced the regex engine, so the parse side is no longer entangled
  with the build side.
- The **declaration contract** landed (PR #90). Builders ask the scanner for a declaration through one
  contract instead of reaching into an index.
- **Provenance** (`OnProvenance`, `SourcePos` in the sketch) already exists and is consumed by the TUI.
  The rambling proposes it as an IR design principle; half of it is built.
- The **`spec` dependency is no longer the only downstream concern** — `cmd/genspec`'s `-validate`
  pulls `go-openapi/validate`, and the playground consumes a JSON envelope.

### The honest scheduling problem

The published roadmap promises **v0.37.0 in September 2026**: "decouple from `Spec`, go1.26+, internal
document model". That is roughly a month, for the biggest internal refactor in the project's history,
following a release week. Naming this now rather than at the September retrospective:

- The published date is a **projection on a maintainers' page**, not a contract with users. It can move.
- The pillar is genuinely severable — §Shape below sketches how — so *something* real can ship in
  v0.37.0 without the whole pillar landing.
- What must not happen is a half-migration living on a branch for a quarter, with the golden suite
  straddling two representations. That is the failure mode this project has explicitly learned to avoid
  (`ramblings/cascading-refactor-antipattern.md`, and the chunking-risk feedback).

## Decisions — settle these before any code

> These are the debate, in dependency order. D1 was one question hiding two; it is split below, and the half that
> gated steps 1–3 is answered, so D2/D2b/D3/D4 are open for debate now.

1. ✅ **D1a — Is the go-openapi JSON Document core real, and does it gate the first increment?**
   **Answered 2026-08-17: real, but not the part we would target — and it does not gate the first increment.**

   Checked against the local clone of `go-openapi/core` at `1a87ddc` (v0.0.3):

   - `json/` **exists and is built** — `lexers`, `stores`, `writers`, `expressions`, `types`, plus benchmarks and
     testdata — and is separately tagged (`json/v0.0.3`), so it versions independently of the umbrella module.
   - `jsonschema/` and `oai/` **do not exist**. They are bullets in the repo README's "Content" list and nothing
     more: absent from `master`, from the only other branch (`yaml-fork-plan`), and from history.

   So the immutable JSON document core is real; the OAI layer a renderer would actually emit into is not started.
   That selects the fallback this plan already sketched — **the 2.0 renderer emits `*spec.Swagger`, keeping today's
   public API exactly, and any Document target becomes a later renderer.** Which was the better order regardless,
   because it makes the first increment non-breaking by construction. Recorded as a decision, not a discovery.

   📌 **`core/oai`'s absence is sequenced, not neglect** (Fred, 2026-08-17). The whole document model rests on
   conformant, bug-free, fast JSON and YAML parsing, and the Go ecosystem does not supply that — which is why all
   of `core`'s effort so far is in `json/`, and why `go-openapi/conformance-suites` exists (empty at
   `8f6fe42`, initial commit) as the eventual home for the large validation corpora and fuzzer seeds those
   parsers need. The consequence for this plan is in D1b: `core/oai` is not merely unstarted, it is **behind a
   foundation that has to be proven first**.

   📌 **And codescan is already a consumer of that foundation, at one edge.** `cmd/genspec-tui` depends on
   `go-openapi/core/json v0.0.3` and `core/json/lexers/yaml-lexer v0.0.3` (the block-position work). The root
   module and `cmd/genspec` still parse YAML with `go.yaml.in/yaml/v3` — that is `internal/parsers/yaml`, the
   sub-parser behind operation / meta bodies and the `security/` block. Observation, not a work item for this
   plan: migrating that sub-parser to core's yaml-lexer is independent of the IR, would give the parser
   foundation a demanding real-world consumer well before `core/oai` is a question, and would buy the grammar
   the same real positions the TUI already gets. Worth its own decision somewhere, just not here.

   ✅ **Update 2026-12-06:** decided and done, in a different form — `internal/parsers/yaml`, `security/`,
   `cliconf` and the YAML renderers now use `go-openapi/go-yaml` v0.0.3 (the same parser core's yaml-lexer
   wraps), not the yaml-lexer itself. `go.yaml.in/yaml/v3` remains only as an indirect dependency of
   `go-openapi/spec`. See `features/yaml-token-positions.md`.

2. 🔍 **D1b — What does the *second* renderer emit?**
   This is the half that was hidden inside D1, and it carries the real external exposure. Steps 1–3 of §Shape are
   internal and now unblocked; **step 4 is the only release-visible one, and it is the one with no answer.**
   Two branches, and they trade the same way as D1a did:

   - **Target `core/oai`** — the architecturally right destination, and the one that finally parks the `spec`
     dependency for the whole org rather than just for codescan's core. But per D1a's 📌 it sits behind a
     foundation: JSON/YAML parsers conformance-proven and fuzzed, then `jsonschema`, then `oai`. The dependency
     chain is knowable in shape even though the date is not, and it is longer than "a package nobody has written
     yet" suggests. The roadmap's "gating but outside our control" caveat applies to *this*, not to D1a.
   - **Target types codescan owns** — ships the visible win sooner and keeps the schedule honest, at the cost of
     inheriting the "our own spec model" problem one layer further out, and of a probable second migration later.

   Knowing the chain behind `core/oai` tilts this: waiting for it means the pillar's user-visible payoff waits on
   two upstream layers plus a conformance corpus. The second migration is the cheaper risk — **provided** step 1's
   renderer interface is designed so that swapping the emission target is a renderer swap and nothing else.

   ⚠️ Do not let this one be settled by drift. Steps 1–3 can proceed while it is open, but the renderer interface
   designed in step 1 is what makes either branch cheap or expensive, so it must be **designed for both** even
   though only one gets built.

3. 🔍 **D2 — Does the IR carry OAI 2.0's shape or the richer 3.x shape?**
   The rambling says: always produce the richer form (`RequestBody`, cookie params), and let the 2.0
   renderer degrade it. That is right in principle and expensive in practice — it means the 2.0
   renderer, which must reproduce today's output *byte for byte*, is doing a downgrade rather than a
   transcription. The cheaper first cut is an IR shaped like what we already emit, widened later.
   Trade-off: the cheap cut risks baking 2.0 assumptions into the IR, which is the whole thing we are
   trying to avoid. **Recommend debating this one first among the modelling questions** — it decides
   how much of the rambling's sketch survives.

4. 🔍 **D2b — Can the *input* express 3.x, and does the grammar have to open up?**
   D2 debates the IR's shape, which is the **output** side. Nothing in this plan yet asks whether the annotations
   can populate a 3.x-shaped IR at all — and a superset IR whose 3.x-only fields have no way to be filled is half
   a feature. Sibling of D2, not downstream of it: the answer changes what "the richer shape" is even worth.

   The surface splits in two:

   - **Inferable without new syntax** — `requestBody` from a body parameter, `content` from consumes/produces,
     `servers` from the existing host/basePath/schemes triple. These come free from the type-driven scan.
   - **Needs authored vocabulary** — `callbacks`, `links`, per-media-type bodies, and any explicit `oneOf` /
     `anyOf` beyond what discriminator discovery already infers. There is no keyword for these, and
     `internal/parsers/grammar`'s keyword tables are **compiled in**: no dialect switch, no registration, no way
     for a third party (or a vendor extension) to add vocabulary without editing the grammar package.

   Two ways out, and the choice constrains D2:

   - **Tables become data** — registerable keyword sets per dialect. The honest reading of "the grammar is not
     extensible", and it is what would let 2.0 and 3.x vocabularies coexist in one parser.
   - **3.x ships as a second compiled-in dialect** — perhaps a third of the work, gets the feature out, and
     leaves extensibility as a later (or v2) question.

   📌 **Scope note:** the *decision* belongs here because it constrains D2. The *work* belongs to Stream 10 —
   this plan should not grow a grammar work-stream.

5. 🔍 **D3 — Does the IR replace `ifaces.SwaggerTypable` and the taggers, or coexist with them?**
   The rambling says `SwaggerTypable` "disappears entirely" and `ValidationBuilder` collapses into a
   plain `Validations` struct. Memory already records the taggers machinery as v2-sunset. If that is
   the plan, then **this pillar is where they die**, and the interface segregation work deliberately
   skipped earlier was correctly skipped. Confirm, because it changes the size estimate a lot: it is
   the difference between "add a layer" and "remove two".

6. 🔍 **D4 — What is the first shippable increment?** See §Shape.

7. 🔍 **D5 — What is the evidence standard?** The project's own rule
   ([[feedback_golden_over_assertions]], [[feedback_schema_discovery_verify_with_witness]]): whole-spec
   goldens, A/B'd, plus a witness fixture — "no golden diff" alone is not proof. For a change this
   size, the bar should be **byte-identical output across the entire golden corpus** for the OAI 2.0
   renderer, with any divergence enumerated as a known-and-argued list rather than tolerated. The
   pattern exists already: `internal/integration/loader_agreement_test.go` compares marshalled
   documents and asserts known divergences. That is the harness this work should reuse rather than
   invent.

8. 🔍 **D5b — What is the oracle for the *second* renderer?**
   D5's byte-identical bar works for steps 1–3 because the oracle is free: **what we emit today**. Step 4 has no
   oracle at all — nothing in this repo can say a 3.x rendering is *correct*, only that it is stable. Sibling of
   D5, and it should be settled before step 4 because it may constrain the renderer interface.

   ⛔ **Not `go-openapi/conformance-suites`** — checked 2026-08-17, it is empty (`8f6fe42`, initial commit, just
   LICENSE and README). Its near-term purpose is the *parser* foundation of D1a's 📌: large corpora for validating
   the JSON and YAML parsers and for seeding their fuzzers. Its README does name OAI documents in eventual scope,
   so it may become an oracle one day, but not on this plan's timeline. Do not plan against it.

   The project's own rule still points the way ([[feedback_reuse_upstream_tests]] — reuse *their* corpus, or
   *their* artifact, as the oracle). Three candidates, not mutually exclusive, in increasing order of what they
   actually prove:

   - **The official OAS 3.1 JSON Schema** — `spec.openapis.org/oas/3.1/schema-base` (dated releases; plain
     `.../schema` is structure-only, `schema-base` adds the 3.1 Schema dialect). The normative artifact, so this
     is the closest thing to a free oracle, and it is offline-able by vendoring the dated schema. Proves
     **well-formedness only**: it cannot say the document describes the right API. Necessary, not sufficient.
   - **2.0 ↔ 3.x cross-check from one IR** — render both from the same build and assert the pair agrees under a
     known downgrade. In-repo, no external tooling, and it catches IR-level mistakes a validator structurally
     cannot see. Weakness: a mistake symmetric across both renderers passes.
   - **Differential against an established converter** — take the 2.0 output we already trust byte-for-byte,
     convert it with a mature 2.0→3.x converter, and diff against our native 3.x rendering. This is the only
     candidate that tests **faithfulness** rather than shape, and it reuses the golden corpus wholesale.
     Divergences get enumerated and argued, exactly as `loader_agreement_test.go` already does. Cost: an
     external, probably non-Go tool, so it belongs in CI or a manual gate rather than in `go test`.

   🔍 Recommendation to debate: vendor the dated OAS schema as the cheap always-on gate, and stand up the
   converter differential once — as a one-off audit over the corpus — rather than as a permanent test.

9. 🔍 **D6 — `go1.26+`?** The published roadmap couples it to this release. Confirm whether it is
   actually a prerequisite of the model work or an unrelated bump that got bundled into the same row.

## Shape — how this could ship without a big-bang branch

> Sketch, not a commitment. Its purpose is to make D4 answerable.

The severability argument: the IR can be introduced **behind** the existing public API, one production
site at a time, because `Run` keeps returning `*spec.Swagger` throughout. Nothing outside the module
observes the change until a second renderer appears.

1. **`ir` package, models only.** The rambling's own `Schema`/`API` layering (Open Questions, last
   bullet) says models are separable from operations. Models are also the largest, most-tested and
   most-quirk-laden surface — so doing them first is the honest test of the design rather than the easy
   half. The schema builder produces `ir.Model`; a 2.0 renderer turns it back into `spec.Schema`.
   Ships as a pure refactor, provable by D5's byte-identical bar.
2. **Operations, parameters, responses.** Same move, three more builders.
3. **Retire the fixpoint machinery** — see §Stateless discovery, which becomes natural here rather than
   being a separate project.
4. **A second renderer** — the first increment a *user* can see, and the point where the pillar starts
   paying for itself. Whether that is OAI 3.x or a JSON Document is **D1b**, still open; what proves it right is
   **D5b**, also open. Steps 1–3 do not wait on either, but step 1's renderer interface must not foreclose them.

Only step 4 is release-visible. Steps 1–3 are internal, individually shippable, and individually
revertible — which is what makes the September date survivable even if the pillar is not finished:
**v0.37.0 can honestly ship "the internal model, models layer" without shipping a v3 document.**

## Stateless discovery — folded in here, requalified

**Requalified 2026-08-17 (Fred): this is a maintainability item, not a performance one.** It arrived as
part of the parsing-on-demand stream, whose performance case was closed by a different route — the
loader's per-package cuts and per-dependency source/export-data choice — leaving the residual prize
measured at ~0.03 s / 11 MB. The architectural argument never depended on the performance one, and it
belongs to this pillar because the IR is what makes it fall out rather than be built.

**What is actually there today** (verified against `master` `27cc6295`, unchanged since the rambling):

- `TypeIndex.ExtraModels` (`internal/scanner/index.go:93`) — discovered models, written **back into the
  scanner's index by the builders**, during Phase 2.
- `common.Builder.postDecls` (`internal/builders/common/builder.go:36`) — a *second*, parallel queue
  doing the same job for parameters and responses.
- `spec.Builder.joinExtraModels` / `buildDiscovered` (`internal/builders/spec/spec.go:311,1093`) — two
  fixpoint loops draining the two queues.
- `ScanCtx.AddDiscoveredModel` carries a comment about a "`Models`↔`ExtraModels` bouncing loop" it has
  to avoid. That comment is the design smell in one line.

**Why it is a maintainability problem.** The build phase mutates the scan phase's data structure, so
there is no clean phase boundary to reason about; two queues that do the same thing must be kept in
step by hand; and the fixpoint is reached by iterating to exhaustion rather than by construction.
Every schema-discovery change has to be argued against all three at once, which is precisely why those
changes carry a witness-fixture rule.

**What replaces it.** The `SchemaCache` from `archive/pull-based-builder.md` §1: build-once, reference-many,
keyed by (package path, type name), with a `pending` set for cycles. Encountering a field of type
`Owner` becomes `cache.Get(pkg, "Owner")` — built now, recursively, memoized. No queues, no write-back,
no fixpoint loop. Fred settled the framing on 2026-08-05: **the cache *is* how the fixpoint is reached
— recast, not removed.**

⚠️ **The one real hazard, already identified:** a cache that reaches the *same* fixpoint by a different
route is a refactor; one that reaches a *different* fixpoint is a behaviour change wearing a refactor's
clothes. Only a whole-document A/B over the golden corpus distinguishes them (D5).

📌 Also carried from the scanner stream: `Names()` / `DefKey()` still read `Comments` for the
`swagger:model` override, so a declaration whose syntax was *deferred* rather than absent would fall
back to its Go name. Harmless today — absence is permanent, never deferred — but it is the one place
laziness would bite, and this pillar is where that stops being hypothetical.

## Trajectory

> Deliberately short. This plan earns a task list after §Decisions, not before.

1. ✅ **Settle D1a** — done 2026-08-17; the first increment targets `*spec.Swagger` and has no external dependency
2. 🔍 **Settle D2/D2b/D3** — the modelling debate proper, expected to take more than one round. D2b is a sibling of
   D2 and should be in the same round: what the IR carries is not separable from what the input can express
3. 🔍 **Settle D4** — the first increment, informed by §Shape
4. 📝 **Write the type design down** as a reviewable document (a `features/` or workshop file), A/B'd
   against a handful of real fixtures before any production code
5. 📝 **Then, and only then**, a build plan
6. 🔍 **Settle D1b/D5b before step 4 of §Shape** — deliberately last in this list, not last in time: they gate only
   the second renderer, but the step-1 interface has to be designed knowing both answers are still open

## Actions

### Before the next session on this

1. 🔍 **Re-read the two ramblings with five months of hindsight** and mark what did not survive. The
   loader-seam guess in `wasm-playground.md` is the precedent: several of its predictions were wrong in
   instructive ways, and saying so up front is what kept round 2 honest.
2. 📝 **Pick the witness corpus now, not later.** D5's bar is byte-identical output over the golden
   suite; knowing *which* fixtures exercise the quirkiest schema paths (allOf edges, aliases,
   discriminated families, cyclic `$ref`, name collisions) is what makes the first increment provable.
3. 🔍 **Grep the grammar's keyword tables** (D2b) — establish how much of the 3.x surface is genuinely inferable
   from the type-driven scan versus how much needs new authored vocabulary. Cheap, and it sizes the D2 debate.

### Answered

1. ✅ **D1a — the state of the go-openapi JSON Document core.** Done 2026-08-17; see D1a. `core/json` is real and
   tagged, `core/oai` does not exist in any branch. The first increment is unblocked and non-breaking; the
   exposure moved to D1b, which gates only the second renderer.
2. ✅ **What `conformance-suites` holds.** Done 2026-08-17: nothing yet, and when it does it will be JSON/YAML
   parser corpora and fuzzer seeds, not OAI documents. Ruled out as a D5b oracle — see the ⛔ there.

## Achievements

Nothing built — plan opened 2026-08-17 as the shaping document the roadmap said was missing.

**Decisions settled: 1 of 9.**

- ✅ **D1a answered** (2026-08-17) ⭐ — the one question whose answer was outside the repository, closed by
  inspection rather than by waiting. Net effect: what the roadmap flagged as "gating but outside our control"
  turned out to gate only step 4, and §Shape's steps 1–3 can start whenever the modelling debate concludes. The
  finding also *split* the question — D1b is the real external exposure and was previously invisible.

## Appendix — risks and open points

- ⚠️ **D1b is the quiet risk, precisely because D1a came back clean.** "The external dependency is resolved" is
  the wrong summary to carry away: it is resolved *for steps 1–3*. The release-visible increment still points at
  a package (`core/oai`) that does not exist and has no timeline, and the temptation will be to leave that open
  until step 4 forces it — by which point the renderer interface is already built. Design for both branches.
- ⚠️ **The 2.0-only oracle is invisible until it is missing.** The golden corpus makes steps 1–3 feel rigorously
  proven, which they are; that rigour does not extend one inch into step 4 (D5b). Do not let the strength of the
  refactor's evidence be mistaken for evidence about the feature.
- ⚠️ **The schedule is the biggest risk, not the design.** A month, post-release, for the project's
  largest internal change. §Shape exists specifically so that v0.37.0 can ship something true rather
  than something whole. Deciding *that* early is worth more than any amount of design velocity.
- **A half-migrated builder set is the specific failure mode.** Two representations straddling the
  golden suite, on a long-lived branch, is the cascading-refactor antipattern this project has already
  written up. Mitigation is in the shape: one builder at a time, each provable, each mergeable.
- **The IR is a superset and will be argued down.** Every "the IR carries X even though 2.0 can't
  express it" is a place someone will later ask why. The rambling's answer (superset, not intersection;
  renderer decides what to drop, with a diagnostic citing `Source`) is right and should be written into
  the package doc, not just this plan.
- **`InputSpec` does not go through the IR.** The rambling is explicit: the base spec is loaded as a
  document and merged at document level, never converted into IR. That is a real constraint on the
  renderer's interface and is easy to forget until it breaks the overlay feature.
- **This pillar deletes abstractions, which is where the surprises live.** `SwaggerTypable`, the
  taggers, `ValidationBuilder`, `postDecls`, `ExtraModels` — each removal is a place where some
  behaviour was encoded implicitly. Expect the golden corpus to catch things nobody documented.
