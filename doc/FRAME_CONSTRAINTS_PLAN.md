# Implementation plan: flexible frames in `pagelayout`

Status: planning document, 2026-11-27. No integration code has been implemented
as part of this plan.

This document turns the design in [FRAME_CONSTRAINTS.md](FRAME_CONSTRAINTS.md)
into proposed implementation stages. It distinguishes settled requirements,
existing API contracts, implementation proposals, and questions still requiring
a decision. Proposals below are not additional agreed requirements.

The existing solver is `arithm/polyn.LinEqSolver`, with the rectangle layer in
`arithm/boxeq`; there is no separate `arithm/lineq` package. See
[BOXES.md](BOXES.md) and [POLYN_OVERVIEW.md](POLYN_OVERVIEW.md).

## 1. Agreed decisions

- **Keep `boxeq` unchanged.** It models aligned rectangles and linear equalities.
  It receives no CSS semantics, inequality solving, scoring, or flow policy.
- **Keep systems local and disposable.** Variables and indices belong to each
  solver instance. Numeric geometry can outlive the solver and symbolic handles.
- **Use one symbolic border rectangle per frame.** The page-layout adapter
  derives the receiving content rectangle using the template's resolved border
  and padding values. Frame-to-frame gaps refer to outer border boundaries.
- **Require strictly positive heights.** Both border-box and receiving-content
  heights must be finite and strictly positive, including for empty secondary
  frames. Bounds and positivity are checked outside the equation solver.
- **Treat CSS sizes as preferred/default geometry for flexible frames.** Optional
  min/max bounds express permitted leeway. Preferred values are distinct from
  mandatory equalities.
- **Separate activation from placement.** Eligible secondary material may be
  placed partially, deferred, or split where its rules permit. Eligible does not
  mean that all material must fit on the current page.
- **Evaluate bounded local alternatives.** A candidate combines a main-flow
  breakpoint, secondary-flow cutoffs, and resolved geometry. Validate and score
  candidates rather than seeking convergence through repeated resizing.
- **Keep typography policy in the composer.** Anchor validity, prefix selection,
  splitting, pending material, and page quality are not solver responsibilities.
- **Do not introduce a new global pagination optimizer.** Extend the existing
  local page selection within the established pagination architecture.
- **Leave the solver's unit convention undecided.** Border/content semantics do
  not establish units for `boxeq`. Existing sibling conversion contracts remain
  relevant evidence for a separate integration decision.

The adapter's geometric translations include:

```text
contentTop = borderTop + topBorder + topPadding
verticalEdges = topBorder + topPadding + bottomPadding + bottomBorder
contentHeight = borderHeight - verticalEdges
borderHeight = requiredContentHeight + verticalEdges
```

Equivalent horizontal translations apply. No additional symbolic content box is
needed.

## 2. Existing APIs and contracts to preserve

These are observations about the current sibling implementation, not proposed
new APIs.

| Owner | Existing capability or contract | Integration consequence |
| --- | --- | --- |
| `pagelayout/template` | Immutable catalogs publish detached `FrameInfo` values with border/content rectangles, edges, paint, and source identity. | Candidate geometry must not mutate the catalog. |
| `template.compileTemplates` | Resolves fixed geometry and discards intermediate sizing constraints. | Flexible templates need retained, detached geometry definitions. |
| `w3c-dom/style` | Checked length parsing already covers min/max properties. | Reuse parsing and diagnostics; extend the narrower template profile explicitly. |
| `css-box-layout/layout` | `ResolveFixedGeometry` supplies fixed border/content geometry. | Reuse it for preferred geometry instead of duplicating CSS sizing. |
| `content.Fit` | Enumerates alternatives with exact fitter-qualified continuations. | Preserve continuation authority; logical positions alone cannot authorize resumption. |
| `content.ComposeFragments` | Composes frozen fragments and reports occupied extent and final fit. | Use actual composed geometry, including spacing and edges. |
| Root `pagelayout` | Enumerates prefixes, validates factual activation, scores arrangements, and publishes frozen pages. | Extend the existing candidate path. |
| `PageAttempt` | `NoFit` means complete enumeration; work limits and interruption are distinct outcomes. | Geometry exploration must not silently weaken that meaning. |
| `typography/glyphing/paragraph` | `PrefixFit.Refit` can reconsider height using retained geometry; changed widths require a new trial. | Height-only reuse is a possible optimization, not permission to reuse line breaks at arbitrary widths. |
| `khipu` | Checkpoints preserve exact accepted prefixes and discretionary carry. | Geometry alternatives must respect accepted content and checkpoint identity. |

Relevant sources:

- [Template compilation](../../pagelayout/template/compile.go) and
  [catalog types](../../pagelayout/template/catalog.go).
- [Template CSS profile](../../pagelayout/template/profile.go) and
  [style adaptation](../../pagelayout/template/adapt.go).
- [Page arrangements](../../pagelayout/page_arrangements.go),
  [outcomes](../../pagelayout/outcomes.go), and
  [loss assessment](../../pagelayout/loss.go).
- [Content fitting](../../pagelayout/content/fit.go) and
  [fragment composition](../../pagelayout/content/compose.go).
- [Fixed geometry](../../css-box-layout/layout/fixed_geometry.go),
  [paragraph prefix fitting](../../typography/glyphing/paragraph/prefix_fit.go),
  and [breaker checkpoints](../../khipu/checkpoint.go).

## 3. Proposed implementation sequence

All stages in this section are proposals. Exact API names, attachment points,
and candidate-generation policy remain subject to the decisions in section 4.

### Stage 1: Retain immutable template geometry definitions

Extend template descriptions to retain:

- preferred geometry and optional bounds;
- hard frame relationships and page anchors;
- explicit dimensions or freedoms supplied by a candidate.

Keep these categories distinct. A preferred height must not also be inserted
unconditionally as a fixed equality. A position that follows another frame
must not remain accidentally pinned to its original coordinate.

**Proposed initial authoring route:** typed Go relationship definitions,
resolved to template-scoped `FrameID`s. Avoid introducing a CSS expression
language in the first integration. How these definitions attach to loading or
to a catalog is still open. Flow names alone do not identify unique frames.

Retain detached data rather than solver instances, DOM nodes, or mutable
callbacks. Templates without flexible definitions retain their fixed behavior.

**Acceptance:** definitions preserve identities and ownership, are immutable on
inspection, distinguish preferred values from hard equations, and reject invalid
frame references without publishing a partial catalog.

### Stage 2: Extend template loading and preferred-geometry validation

Extend the template CSS profile for the agreed min/max properties. Reuse
`w3c-dom` checked values and existing declaration auditing, including losing and
nonmatching declarations. Preserve source locations and original error causes.

Keep bounds in page-template data; do not add page-composition policy to the CSS
core. Continue using `layout.ResolveFixedGeometry` to establish preferred
rectangles, with explicit treatment of how bounds constrain content dimensions
and how the adapter translates those to border dimensions.

Validate the preferred arrangement and relationship definitions before catalog
publication. Define which default anchors and candidate parameters complete the
system rather than silently assigning arbitrary values to free variables.

**Proposed empty-frame fallback:** if no positive shrink target is configured,
retain the preferred height. Do not synthesize an epsilon-sized receiver. This
fallback is not yet agreed.

**Acceptance:** fixed-template behavior remains stable; bounds and defaults have
checked semantics; malformed or contradictory definitions produce structured
diagnostics.

### Stage 3: Add the geometry adapter

**Proposed location:** alongside template geometry, with no dependency on root
pagination or content types. The composer supplies numeric requirements for one
alternative; the adapter returns detached frame descriptions. The precise public
boundary is still open.

Each alternative uses a fresh solver and follows this sequence:

1. Create a `polyn.LinEqSolver` and one `boxeq.Box` per frame.
2. Add hard template relationships and candidate-specific requirements.
3. Inspect every fluent chain's `Err()` and stop on failure.
4. Extract complete numeric border geometry.
5. Derive content rectangles using resolved edges.
6. Produce copied frame descriptions retaining IDs, flow names, paint, and source
   references.

Discard failed alternatives with their solvers. No rollback API is required.
Neither the immutable template nor an earlier candidate is modified. Published
pages retain no solver, expression, or constraint-chain handles.

Handle conversions at the existing module boundaries, with finite/range checks.
Do not introduce a unit policy into `boxeq` as part of this stage.

**Acceptance:** coupled heights and shared boundaries resolve correctly; edge
translation occurs once; incomplete systems report a meaningful failure; repeated
independent resolutions do not share mutable state.

### Stage 4: Reuse geometry validation for candidates

Factor or reuse the existing template checks so candidate geometry is checked
for finite values, positive border/receiving dimensions, configured bounds,
page containment, nonoverlap, and consistent content offsets.

Validate the geometry actually supplied to fitting, including narrowing from
solver `float64` values to layout `float32` rectangles. Existing containment
tolerances must not make a zero-height receiver acceptable. Check that numeric
conversion has not materially broken required relationships.

**Proposed failure distinction:** invalid definitions or missing required
configuration are errors; a well-formed candidate that conflicts with a chosen
size or violates bounds is infeasible and may be skipped. Unsupported behavior,
numeric failure, cancellation, and work limits must not be silently classified
as infeasibility. Exact result/error types remain to be designed.

**Acceptance:** empty frames remain positive; border-only positive heights with
no receiving area are rejected; discarded candidates leave input state intact.

### Stage 5: Integrate candidate geometry into `PageAttempt`

Refactor page enumeration so fitting and assessment use candidate-specific
frame descriptions instead of always reading catalog dimensions.

**Proposed first working milestone:** fixed widths with flexible vertical
geometry. This covers main/footnote allocation without introducing
width-dependent rebreaking in the first iteration. It is a staging proposal,
not a permanent restriction on frame relationships.

For that milestone:

1. Enumerate meaningful main and secondary prefixes at fixed widths, using
   explicit finite exploration heights.
2. Retain exact fitting alternatives and continuations from `content.Fit`.
3. Measure selected secondary fragments with `content.ComposeFragments`,
   including effective spacing and edges.
4. Generate geometry alternatives from preferred sizes, permitted limits, and
   selected-content requirements.
5. Resolve each geometry and check the chosen fragments against its actual
   receiving rectangles.
6. Revalidate activation from the fragments actually selected for that page.

Exploration rectangles are not publishable page geometry. Their completeness
for the supported prefix family must be established before relying on them.
`DeferVerticalBounds` retains its existing narrow role in intermediate
composition; final physical fit is mandatory.

A candidate has a selected main prefix. If another anchor could fit after
resizing, that is another candidate, not a reason to mutate the current choice
and repeat until convergence. Pending and newly activated material remain
distinct from the scheduled secondary prefix.

At unchanged widths, establish frozen-fragment reuse through comparisons with
fresh fitting. `PrefixFit.Refit` is a possible later optimization behind the
typography adapter; root pagination should not acquire a direct typography
dependency merely to use it.

**Acceptance:** relationships can precede known dimensions; a page can activate
two secondary items while placing only one; final anchor legitimacy and exact
continuations remain correct for every accepted alternative.

### Stage 6: Preserve search contracts and extend scoring/publication

Count exploration, geometry solving, and final composition in the attempt's
work accounting. Keep deterministic ordering and the existing loss/progress
tie-breaking. Preserve the current span search and selection of one locally
best page per template attempt.

The supported finite candidate family must have an explicit contract. Exhausting
a work limit remains a limit outcome. If choices are pruned heuristically, report
that limitation explicitly instead of claiming complete `NoFit` enumeration.

Extend `PageAssessment`, `LossPolicy`, and `Score` to represent deviation from
preferred geometry. **Proposed initial measure:** a nonnegative, normalized
dimension-deviation component. Its precise formula, scope, and coefficient are
open. Existing carry, split, underfill, and main-progress behavior remains in use.

Score with resolved dimensions and freeze those same rectangles into the
selected `PageFrame`s. Rendering must not revert to preferred catalog geometry.
Preserve source identities, pending material, exact successor continuations,
span-closing rules, and output lifetimes.

**Acceptance:** stable results under deterministic enumeration; limits remain
distinct from infeasibility; frozen pages remain usable after temporary geometry
systems and execution objects are released.

### Stage 7: Extend to width alternatives when needed

After the vertical milestone, introduce explicit width alternatives and fit each
from the same incoming continuation. Accepted content from earlier pages remains
locked. Changed suffix widths require appropriate new trials; height-only reuse
cannot be assumed to preserve valid line breaks.

The linear adapter can express horizontal relationships without teaching the
solver about text. This stage's candidate family and reuse rules need separate
tests before it becomes supported behavior.

## 4. Open questions and proposed defaults

The following are not settled by the design note or this plan.

| Question | Proposal or constraint on the decision |
| --- | --- |
| How are relationships authored and attached to templates? | Start with typed Go definitions; decide attachment and stable frame-reference rules before implementation. |
| Which CSS insets remain hard anchors on a flexible axis? | Classify anchors explicitly; do not freeze every preferred coordinate or silently release every inset. |
| How does an empty frame obtain a positive target when no positive lower target is given? | Proposed fallback: retain preferred height. No invented universal minimum. |
| What do omitted min/max values mean? | Define using supported CSS semantics and explicit page-template policy; specify finite exploration ceilings separately. |
| Which candidate family is completely enumerated? | Define main breakpoints, secondary cutoffs, geometry variants, and enumeration order. Keep `NoFit` truthful. |
| Are fixed-width vertical layouts the first delivery scope? | Recommended staging; width alternatives follow rather than being silently approximated. |
| What is the geometry-deviation score? | Proposed nonnegative normalized dimension measure; formula, participating frames, and coefficient require agreement/calibration. |
| What is the adapter's package/API boundary? | Keep it independent of content and root pagination; exact location and signatures are not fixed. |
| How are values converted between the solver and layout APIs? | Respect existing contracts and checked conversion; discuss units separately without imposing them on `boxeq`. |
| Which numeric failures reject a candidate versus abort the attempt? | Distinguish genuine infeasibility from invalid programs, unsupported behavior, and execution failures. |

The three primary prerequisites are the relationship-definition contract, the
empty-frame target policy, and the finite candidate-enumeration contract. Resolve
other stage-specific questions before implementing their affected behavior.

## 5. Proposed verification and completion criteria

Add tests with each implementation stage, rather than postponing them until
integration is complete:

- Fixed templates preserve their existing geometry and selection behavior.
- Border/padding offsets are accounted for exactly once.
- Coupled heights solve when relationships precede individual dimensions.
- Zero, negative, nonfinite, out-of-bounds, overlapping, and edge-consumed
  receiving geometry is rejected appropriately.
- Empty secondary frames retain positive height.
- A valid page can defer a second activated secondary item and retain it pending.
- Allowed splits preserve exact continuation state and source order.
- Placements without a final valid anchor or prior activation are rejected.
- Rejected alternatives leave catalogs, input states, and earlier output intact.
- Work interruption is distinct from completed `NoFit` enumeration.
- Geometry deviations affect scoring without weakening existing checked loss
  arithmetic or the positive per-page lower bound.
- Selected pages retain their resolved geometry after temporary solvers and
  execution resources are released, subject to existing borrowed-resource rules.

Use deterministic fitting fixtures first, followed by existing pinned-font
integration fixtures. Compare small candidate families with an independent
exhaustive oracle. Check proposed reuse against fresh fitting; do not infer reuse
validity from matching logical positions alone.

Run formatting, focused tests, the `pagelayout` suite, and vet for implementation
changes. Follow each sibling's instructions and run its relevant regressions if
a shared API actually changes. No sibling API change is presumed necessary just
because a module is listed here. This document-only planning step runs no Go
tests and changes no implementation.
