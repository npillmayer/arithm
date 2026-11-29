# Implementation plan: flexible frames in `pagelayout`

Status: planning document, updated 2026-11-29. The agreed direction is optional,
loader-created template solvers cloned for each trial, separate template shrinking
directives, and completion from preferred geometry. Default-geometry resolution
remains in stage 2. The `Clone()` and `Rebind()` APIs below are implemented in
`arithm`, with regression tests and concurrent-use checks. Stage 2 now proposes
a concrete session-based constraint-loader API, its lifecycle, ownership, and
error semantics. That API remains a proposal; completion order and fallback
policies also remain open as identified below. The page-layout integration itself
has not been implemented as part of this plan.

This document turns the design in [FRAME_CONSTRAINTS.md](FRAME_CONSTRAINTS.md)
into proposed implementation stages. It distinguishes settled requirements,
existing API contracts, implementation proposals, and questions still requiring
a decision. Proposals below are not additional agreed requirements.

The existing solver is `arithm/polyn.LinEqSolver`, with the rectangle layer in
`arithm/boxeq`; there is no separate `arithm/lineq` package. See
[BOXES.md](BOXES.md) and [POLYN_OVERVIEW.md](POLYN_OVERVIEW.md).

## 1. Agreed decisions

- **Keep the `boxeq` geometry model unchanged.** It models aligned rectangles
  and linear equalities. It receives no CSS semantics, inequality solving,
  scoring, or flow policy. Generic support for handles referring to a cloned
  solver is implemented as `Rebind()` and documented in stage 2.
- **Keep systems local.** A template retains a private base solver that is never
  modified after publication. Every trial receives an independent clone that can
  be discarded. Numeric page geometry outlives those trial solvers and handles.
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
- **Keep constraints optional.** A missing loader or a loader contributing no
  constraints preserves existing geometry, frame filling, and page selection.
  Configuring the loader alone must not activate flexibility.
- **Keep preferred geometry separate from the permanent equations.** Numeric
  CSS defaults do not automatically become equalities in the base solver.
  They remain available for completing unresolved geometry in a trial.
- **Make constraint notation pluggable at loading.** An optional constraint
  loader has access to frame IDs, parsed source, and computed default geometry.
  It creates the template's solver and frame boxes and enters equations directly
  through `boxeq`/`polyn`. No second affine-expression API is required.
- **Let the loader's equations define hard geometry.** The loader can retain a
  CSS-derived value by entering it as an equality, or leave a quantity to follow
  from relationships and later trial requirements. A separate fixed/flexible
  coordinate mask is not required for this purpose.
- **Keep shrinking directives in the page-template.** They describe how selected
  content supplies dimensions, separately from the equation system. The layouter
  translates measured requirements into trial equations.
- **Complete unresolved geometry from preferences.** After content-driven
  requirements propagate, introduce preferred geometric values one at a time,
  reconsidering what remains unresolved after each step. The exact order and
  response to an unsuitable preferred choice remain open.
- **Resolve and validate default geometry in stage 2.** A successful load must
  publish a usable default arrangement. Resolve it on a clone of the base solver,
  using preferred geometry for completion. The saved base must not acquire those
  temporary completion equalities.

These decisions supersede the earlier proposals for detached frame-quantity
expressions, a mandatory parameter/default declaration model, and a catalog
containing no solver state. Public catalog inspection remains immutable and
numeric; the retained solver and its frame associations are private. Reinvoking
the constraint-loader for every trial is an alternative considered but not the
selected direction.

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
| `template.compileTemplates` | Resolves fixed geometry and discards intermediate sizing constraints. | Flexible templates need retained preferences, bounds, shrinking directives, and a private base system. |
| `w3c-dom/style` | Checked length parsing already covers min/max properties. | Reuse parsing and diagnostics; extend the narrower template profile explicitly. |
| `css-box-layout/layout` | `ResolveFixedGeometry` supplies fixed border/content geometry; neither it nor `ComputedStyle` currently carries min/max bounds. | Reuse it for CSS preferred geometry; retain and check bounds in the template adapter. |
| `template.Load` and file-loading wrappers | `LoadOptions` already carries optional loading context; loading publishes a complete catalog or a `LoadError`. | Add the optional loader through the existing options path and preserve all-or-nothing publication. |
| `polyn.LinEqSolver` | `Clone()` independently copies equations, solved values, and allocation state without inheriting the resolver. Equations cannot be removed, and submissions do not promise rollback. | Use clones for template snapshots and trials; never overwrite a fixed value to implement resizing. |
| `boxeq.Box`, `polyn.Expr`, and `polyn.Point` | `Rebind()` obtains corresponding handles in the same solver or an eligible direct clone. `NewBox` allocates new variables and adds alignment equations. | Rebind existing frame handles after cloning instead of creating additional boxes. |
| `content.Fit` | Enumerates alternatives with exact fitter-qualified continuations. | Preserve continuation authority; logical positions alone cannot authorize resumption. |
| `content.ComposeFragments` | Composes frozen fragments and reports occupied extent and final fit. | Use actual composed geometry, including spacing and edges. |
| Root `pagelayout` | Enumerates prefixes, validates factual activation, scores arrangements, and publishes frozen pages. | Extend the existing candidate path. |
| `PageAttempt` | `NoFit` means complete enumeration; work limits and interruption are distinct outcomes. | Geometry exploration must not silently weaken that meaning. |
| `typography/glyphing/paragraph` | `PrefixFit.Refit` can reconsider height using retained geometry; changed widths require a new trial. | Height-only reuse is a possible optimization, not permission to reuse line breaks at arbitrary widths. |
| `khipu` | Checkpoints preserve exact accepted prefixes and discretionary carry. | Geometry alternatives must respect accepted content and checkpoint identity. |

Relevant sources:

- [Template compilation](../../pagelayout/template/compile.go) and
  [catalog types](../../pagelayout/template/catalog.go).
- [Collection loading](../../pagelayout/template/load.go),
  [file-loading wrappers](../../pagelayout/template/file.go), and
  [diagnostics](../../pagelayout/template/diagnostic.go).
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
- [Solver state](../polyn/lineq.go), [expressions](../polyn/expr.go), and
  [box handles](../boxeq/box.go).

## 3. Implementation sequence and decision status

Stages 1 and 2 follow the agreed ownership and loading model above, using the
implemented cloning primitives for future default resolution. The trial lifecycle
in stage 3 also records the agreed cloning and preferred-completion direction.
Loader and adapter APIs, diagnostic policy, and completion choices are still
proposals or open questions. The later candidate-search and scoring stages remain
proposals.

### Stage 1: Retain template geometry, sizing directives, and a private base system

**Agreed scope:** retain numeric preferred geometry, optional bounds, separate
shrinking directives, and the loader-created equation system with its frame-box
associations. Preserve the behavior of templates without additional constraints.
The public catalog stays immutable; it exposes no mutable base solver or boxes.

| Retained information | Responsibility | Use during a trial |
| --- | --- | --- |
| Preferred geometry | Existing CSS resolution supplies numeric positions and dimensions. | Initializes numeric frame descriptions and supplies completion preferences; does not pre-solve flexible variables. |
| Optional bounds | The template records permitted content dimensions. | Checked outside the equation solver. |
| Base equation system | The constraint-loader creates boxes, hard anchors, and relationships. | Cloned independently for each trial. |
| Frame associations | Template-local frame IDs identify boxes in the base system. | Used to obtain corresponding box handles in the clone. |
| Shrinking directives | The page-template describes content-driven sizing, separately from equations. | Tell the layouter which measured dimensions to submit. |
| Source and presentation metadata | Existing IDs, flow names, edges, paint, and source references. | Retained in detached output frame descriptions. |

The loader enters relationships using the existing API, for example:

```go
err := notes.Constrain().
    Top(main.Bottom().Plus(5)).
    Err()
```

`Top()` and `Bottom()` already refer to box-corner coordinates. Current local
corner order is top-left, top-right, bottom-left, bottom-right, indexed 0–3.
No detached frame-quantity expression language is introduced. Hard CSS anchors
are ordinary equalities too: the loader can read the computed top of main and
bottom of notes, rather than repeat their numeric values in its source notation.

Consider this vertical example. Numbers are illustrative and establish no solver
unit convention; horizontal geometry is assumed fixed separately.

```text
saved base system:
    top(main) = 40
    bottom(notes) = 640
    top(notes) = bottom(main) + 5

CSS preferred geometry, outside the base equations:
    height(main) = 450
    height(notes) = 145

page-template directive:
    notes fits selected content vertically at its fixed width

one trial adds:
    height(notes) = 85

result:
    top(notes) = 555
    bottom(main) = 550
    height(main) = 510
```

The trial resolves previously unknown coordinates. It does not replace a solved
height of 145 with 85. The base must not contain the preferred main height, notes
height, or notes top as hard equalities unless the loader intends to fix them.
The numeric default geometry remains available independently.

**Separate sizing directives:** shrink-to-fit belongs to the template and can
apply to one axis. For notes at a known width, the layouter measures the selected
content, respects the bounds, and submits a required height. With the retained
anchors and gap above, the main frame receives the remaining height through the
equations. The solver neither measures content nor maximizes main-flow space.
The directive's notation and exact data type remain open.

An illustration may instead vary in both dimensions while preserving an intrinsic
aspect ratio. For a known constant ratio, this is still a linear relationship:

```text
borderWidth - horizontalEdges
    = aspectRatio * (borderHeight - verticalEdges)
```

This expresses a ratio for the receiving content area. If the ratio is known at
template loading, the equation can be permanent; if it comes from content chosen
for a trial, it belongs to that trial. Choosing scale, permitting enlargement,
and treating natural dimensions as preferences are separate sizing-policy
questions. The first integration need not implement every such policy.

Identity and ownership requirements:

- Reuse `FrameID`, the existing one-based source-order identity scoped to a
  template. It is not an HTML `id`, and a flow name need not identify a unique
  frame. Frames in one template refer to boxes in one solver.
- Preserve `SourceRef` values and validate frame associations. All frame boxes
  must be available before relationships refer to them, including forward
  references to later frames. Cross-template equations are outside this plan.
- Retain the base system privately and never mutate it during default resolution,
  inspection, or trials. Copies of numeric metadata exposed to clients must not
  share mutable storage with the catalog.
- Keep the original DOM, source handle, constraint-loader, and loading callbacks
  out of the published template. The chosen clone approach needs none of them
  for later trials.

**Proposed ownership implementation:** take an independent snapshot of the
loader's returned system, including corresponding frame handles, before retaining
it. This prevents a loader that still holds its construction handles from
mutating the published base. A plain Go struct copy is not sufficient. Stage 2
specifies the [proposed snapshot and rebinding protocol](#proposed-ownership-and-cloning-protocol).
Additional public inspection APIs for preferred geometry remain open; the base
solver and its boxes are not exposed by catalog inspection.

**Proposed acceptance tests:** preserve fixed-template behavior, validate frame
associations and template scope, isolate mutable metadata, and distinguish CSS
preferences and shrinking directives from permanent equations. Clone/rebind
primitives are implemented; stage 2 still needs to establish ownership isolation
in the template adapter before publishing a constrained catalog. No candidate
enumeration is introduced in this stage.

### Stage 2: Load constraints and resolve default geometry

**Agreed responsibilities:** accept an optional loader that constructs the
template solver, without fixing an authoring notation; retain bounds and separate
shrinking directives; clone the base to resolve and validate default geometry
before catalog publication. Use the implemented cloning and handle support here,
rather than deferring default resolution to candidate integration in stage 3.

#### Constraint-loader interface

The loader needs the parsed-source handle, frame IDs, and computed default frame
geometry. It creates a `polyn.LinEqSolver`, one `boxeq.Box` per frame, and the
permanent equations. It returns the solver together with the frame-to-box
associations, or an explicit indication that no constraints were loaded.

Interpret “after the template has been loaded” as after source discovery,
styling, and preferred-geometry preparation, but before catalog publication.
Do not insert all numeric CSS coordinates into the solver before calling the
constraint-loader. Only the loader's chosen hard values and relationships belong
to the base. Which variables become algebraically dependent is not a declaration
of design intent; the equations themselves supply the requirements.

##### Proposed public interfaces

**Decision status:** optional loading, loader-created solvers and boxes, direct
`boxeq` equations, private bases, and cloning per trial are agreed. The following
Go interfaces, callback protocol, nil-result conventions, source-view methods,
snapshot procedure, and diagnostic details are proposals for `pagelayout/template`.
They are not implemented or newly agreed by documenting them here. The generic
`arithm` clone/rebind contracts in the next section are already implemented.

Extend the existing options path used by `Load` and its file-loading wrappers:

```go
// Package template; proposed declarations.
type LoadOptions struct {
    SourceName  string
    Stylesheets []Stylesheet

    // Optional. Nil preserves existing fixed-template behavior.
    Constraints ConstraintLoader
}

type ConstraintLoader interface {
    BeginTemplate(input ConstraintInput) (ConstraintSession, error)
}

type ConstraintSession interface {
    LoadFrame(id FrameID) error
    Finish() (*ConstraintSystem, error)
}

// ConstraintSystem is the loader's construction result, not the retained base.
// Loading takes an independent snapshot before retaining it.
type ConstraintSystem struct {
    Solver *polyn.LinEqSolver
    Boxes  map[FrameID]*boxeq.Box
}
```

`BeginTemplate` prepares one session for one template. The loader creates its
solver and all frame boxes with `boxeq.NewBox` before the first `LoadFrame` call.
It retains the input and its box map in the session, so every frame hook can
refer to any frame, including one later in source order. Each box constructor
already submits its alignment equations. `Finish` may add template-wide equations
and returns the resulting system and associations; it does not complete unknown
coordinates from preferences.

This proposal retains the per-frame hook while providing a template-wide
preparation phase. It supersedes the earlier detached `FrameConstraints` return
type. The cost is a small session interface; a single template-level callback
that performs its own frame iteration remains an alternative if the per-frame
hook is not retained.

##### Proposed input and source access

`ConstraintInput` is an opaque, read-only handle supplied by `template`. Its
accessors use the existing numeric catalog types:

```go
type ConstraintInput struct {
    // Unexported fields.
}

func (in ConstraintInput) TemplateID() string
func (in ConstraintInput) Page() PageInfo

func (in ConstraintInput) Frames() []FrameInfo
func (in ConstraintInput) Frame(id FrameID) (FrameInfo, bool)
func (in ConstraintInput) FrameByHTMLID(id string) (FrameID, bool)

func (in ConstraintInput) Document() SourceNode
func (in ConstraintInput) TemplateElement() SourceNode
func (in ConstraintInput) FrameElement(id FrameID) (SourceNode, bool)
```

`Frames()` returns copied descriptions in source order; `Frame` and `Page` return
value copies. These are the CSS-derived **preferred** rectangles before constraint
resolution, not the final resolved defaults. A missing frame lookup returns
`false`. `FrameByHTMLID` resolves an exact HTML ID only among this template's
frames. This avoids ambiguity when templates reuse an HTML ID; associations
always use the existing template-local `FrameID`, not HTML IDs or flow names.

The proposed source wrapper exposes inspection without mutable `*html.Node`
pointers:

```go
type SourceNode struct {
    // Unexported fields.
}

func (n SourceNode) Name() string
func (n SourceNode) Attr(name string) (string, bool)
func (n SourceNode) Text() string
func (n SourceNode) Children() []SourceNode
func (n SourceNode) Source() SourceRef
```

The intended semantics are node names (including document/text node names),
attribute lookup, textual content, ordered child inspection, and original source
references. Exact traversal and text conventions should be finalized with this
source-view API. Returned child slices are independent of the source tree.
`Document()` exposes the original parsed collection; template and frame element
accessors refer to that same source, not an isolated styling clone. The view is
borrowed for loading and must not be retained by the catalog or saved system.

Computed geometry supplies preferences without requiring the loader to repeat
CSS resolution. Bounds and shrinking directives remain separate template
metadata; they are not fields of `ConstraintSystem` or an additional equation
language. The adapter owns their interpretation and enforcement.

This interface does not itself widen the supported HTML or CSS profile. A
loader may interpret available source information or external configuration,
but a notation needing currently unsupported markup or CSS declarations needs
a separate profile decision. In particular, injected interpretation does not
bypass declaration auditing or introduce automatic external resource loading.

##### Proposed session lifecycle and absence semantics

1. Discover and style the template, validate supported values, and prepare all
   preferred frame geometry and sizing metadata before invoking the loader.
   Joint geometry checks for a constrained template apply to its resolved
   default, as described below.
2. If `LoadOptions.Constraints` is nil, use the existing fixed-template path.
   Otherwise call `BeginTemplate(input)` once for this template. An error fails
   loading; `nil, nil` skips constraints for this template without frame hooks
   or a `Finish` call.
3. For a non-nil session, call `LoadFrame(id)` once per frame in source order.
   All frame boxes must already exist. An error stops this session; remaining
   frame hooks and `Finish` are not called. `Finish` is not a cleanup hook.
4. After all frame hooks succeed, call `Finish()` once. An error fails loading;
   `nil, nil` means no additional constraints for the template. A non-nil result
   explicitly activates the constrained path and must pass result validation.
5. Validate and snapshot that result, resolve default geometry on a further
   clone, and validate the resolved arrangement. Publish the immutable catalog
   only after the whole collection succeeds.

If a callback returns both a value and an error, the error takes precedence and
the value is discarded. Callbacks run only during loading, never during catalog
inspection, trial resolution, or rendering.

A nil loader, or a nil session/final result returned without error, preserves
the existing fixed geometry and frame-filling behavior, including validation.
No solver completeness requirement is imposed on that path. An empty contribution
for one frame does not mean it is unrelated: another frame's equations may refer
to it. Absence is decided for the template as a whole.

Do not infer absence from equation-map sizes. Alignment equations exist for
every box, and redundant relationships may disappear during simplification.
A non-nil result containing only alignment equations still requests constrained
geometry. A non-nil result with a nil solver is invalid, not an absence signal.

The loader's equations choose the hard geometry. For example, assume `main` and
`notes` are session boxes, and `mainDefault` and `notesDefault` are their input
`FrameInfo` values. With horizontal geometry handled separately, a frame hook
could enter:

```go
if err := main.Constrain().
    Top(polyn.Const(float64(mainDefault.BorderBox.Y))).
    Err(); err != nil {
    return err
}

return notes.Constrain().
    Bottom(polyn.Const(
        float64(notesDefault.BorderBox.Y) +
            float64(notesDefault.BorderBox.H),
    )).
    Top(main.Bottom().Plus(5)).
    Err()
```

This fixes main's top and notes' bottom using preferred geometry while leaving
their heights for later resolution. It introduces no separate fixed/flexible
mask or solver unit convention. Preferred heights are not submitted by default.

##### Proposed ownership and cloning protocol

The agreed private-base model requires isolation from loader-held aliases. The
proposed implementation uses the existing `Clone()` and `Rebind()` operations at
each ownership boundary:

1. Require exactly the template's frame IDs in `ConstraintSystem.Boxes`, with
   one valid box per frame belonging to `ConstraintSystem.Solver`. Missing or
   extra associations, nil/invalid boxes, and a nil/uninitialized solver fail
   loading. A base with unresolved coordinates is valid at this point.
2. Call `result.Solver.Clone()` to create the private base. Build a fresh frame
   map in source order by calling `result.Boxes[id].Rebind(privateBase)`. Successful
   rebinding into this new direct clone checks that the boxes belong to the
   returned solver. Matching variable numbers in another solver are insufficient.
   If any operation fails, discard the partial snapshot and fail loading.
3. Retain only the cloned solver and newly rebound map as the private base. The
   result struct, loader-owned map and handles, input source, loader, and session
   are not retained by the catalog. `Clone()` also omits the variable resolver;
   loader callbacks do not become callbacks on the base or its trials.
4. For loading-time default resolution, clone the private base and rebind the
   **private base's** boxes to that clone. Complete and validate its geometry;
   publish detached numeric defaults, keeping original preferences separately.
   The completed default solver is not the base for later page trials.
5. For each page trial, independently clone the private base and rebind those
   same base handles. Content-size and preferred-completion equalities affect
   only that trial. Start fresh constraint chains on its rebound handles.

The ownership sequence is:

```text
loader system
    -> private base
        -> default-resolution clone
        -> page-trial clone
        -> another page-trial clone
```

Every arrow means `Clone()` followed by `Rebind()` from the immediately preceding
system's handles. Loader handles cannot be rebound directly into default or page
trials: those are indirect descendants. Branching a trial likewise requires
rebinding that trial's handles. Use no `NewBox` calls for correspondence, since
they would allocate additional variables and equations instead.

Copying both equation storage and the association map prevents later mutations
through loader-held references from changing the saved base. Published catalog
inspection stays numeric; it exposes neither the mutable base solver nor boxes.

**Proposed loading concurrency contract:** callbacks execute sequentially within
one load. A caller sharing a loader across concurrent loads is responsible for
its shared state; the interface provides no implicit synchronization. The loader
must keep its returned solver, box handles, and map unchanged until that load
returns, allowing a synchronous snapshot without races. It may subsequently
modify its own retained construction state without affecting the catalog.

After safe publication, the unchanged private base supports concurrent cloning
and rebinding for independent trials. Each mutable trial solver is used
sequentially. These are applications of the implemented clone/rebind guarantees
below, not new locking or atomic-snapshot guarantees.

##### Proposed loader error semantics

Preserve the existing all-or-nothing `LoadError` contract. Return no catalog on a
failure and leave previously published catalogs unchanged. Preserve original
causes through wrapping so callers can use `errors.Is` and `errors.As`.

| Failure | Proposed diagnostic context and handling |
| --- | --- |
| `BeginTemplate` or `Finish` returns an error | Attach the current template's `SourceRef`; preserve the callback's cause and discard any returned value. |
| `LoadFrame(id)` returns an error | Attach that frame's `SourceRef`; preserve the cause and stop the session without calling later hooks. |
| Invalid solver or frame associations | Report a constraint-result validation failure, with frame context when identifiable and template context otherwise. Missing/extra IDs and nil boxes are not treated as no constraints. |
| `Clone()` or `Rebind()` fails | Preserve the original `polyn`/`boxeq` error, with frame context for a rebinding failure. Discard the partial snapshot; never repair ownership by allocating replacement boxes. |
| Default completion or geometry validation fails | Preserve the relevant cause and frame/template context. Report inability to produce a valid default under the chosen completion policy, not proof that all completions are infeasible. |

The underlying clone/rebind errors are [specified below](#errors-and-failure-results).
New loader diagnostic stage/code names remain to be chosen; this proposal does
not introduce another set of solver error sentinels.

The loader must propagate every construction or equation-submission error,
including each fluent chain's `Err()`. A failed submission may have accepted a
prefix of its equations. The adapter cannot discover an error that the loader
discarded, and cloning neither repairs nor rolls back that state. Such a session
must return an error rather than publish its partial system.

Preferred-completion order, recognition of implied dimensions, and alternative
choices after a failed preference remain separate adapter decisions. They do not
belong in `Finish`, and this interface alone does not settle them.

#### Cloning and corresponding handles

**Agreed mechanism:** clone the saved base for every trial, including the
loading-time default-resolution trial. Cloning must preserve the equations and
already solved hard values while isolating all subsequent propagation and
variable allocation. The base may intentionally remain underdetermined.

The following signatures and contracts are **implemented in `arithm`,
2026-11-29**. Their page-template integration remains planned. See the
[polyn usage example](../polyn/README.md#independent-trials-with-clone-and-rebind)
and [box trial example](../boxeq/README.md#clone-a-system-and-rebind-its-boxes).

APIs in `polyn`:

```go
func (s *LinEqSolver) Clone() (*LinEqSolver, error)

func (e Expr) Rebind(target *LinEqSolver) (Expr, error)

func (p Point) Rebind(target *LinEqSolver) (Point, error)
```

API in `boxeq`:

```go
func (b *Box) Rebind(target *polyn.LinEqSolver) (*Box, error)
```

`Clone()` returns an ordinary, independently mutable solver. `Rebind()` returns a
new handle; it does not redirect or mutate the original handle. Because
`boxeq.Point` aliases `polyn.Point`, the point method also covers box corners.

##### `Clone()` contract

- Deep-copy the dependent and solved equation maps, including every polynomial's
  coefficient map. No mutable equation storage is shared with the source.
- Preserve variable IDs and the allocation high-water mark, including reserved
  but unresolved variables. Later allocations and propagation are independent.
  Exhausting the ID range does not prevent cloning because cloning reserves no
  new variable IDs.
- Preserve both partially and fully solved state. Do not assign values to free
  variables, resubmit equations, propagate new consequences, or collect capsules.
- Do not invoke resolver methods or emit solved-variable notifications. The new
  solver has no `VariableResolver`; a caller may explicitly install one through
  `SetVariableResolver`. Installing it retains the existing contract: already
  solved values are not replayed and remain queryable through `Value()`.
- Return `nil` and an error for an invalid receiver, as specified below. Leave
  the source unchanged on success and failure.

Cloning preserves the current state; it does not repair or undo an earlier failed
submission. Only successful constraint loading may supply the template base.
Likewise, keep trial-specific content sizes and preference equalities out of that
base. A clone of a fully completed default system would freeze those choices into
every trial.

##### `Rebind()` contract and direct-clone restriction

For a box, rebinding creates a new `Box` referencing the corresponding eight
scalar IDs in the destination solver. It submits no equations and allocates no
solver variables. Alignment is already part of the cloned state; calling
`NewBox` here would allocate a different box.

For an expression, preserve its symbolic coefficients and constant and associate
its variable references with the target. Do not substitute the source's current
numeric values or transfer equations added since cloning. Solver-independent
constants remain independent. An expression that retains a solver association
even after cancellation is still subject to the source-identity checks.

For a point, validate and rebind both coordinate expressions as one operation.
Both must retain a consistent solver association, allowing independent constants
as the existing point API does. Return no partial point on failure. Rebinding a
constant-only point preserves its independence and does not make it a constraint
target.

The destination must be an initialized solver, even for constant expressions.
For solver-bound handles, use the following compatibility rules:

| Destination relative to the handle's solver | Result |
| --- | --- |
| The same solver | Return an equivalent new handle. |
| A direct clone whose snapshot includes every referenced variable ID | Return the corresponding handle in that clone. |
| An unrelated solver, a sibling clone, an ancestor, or an indirect descendant | Reject with `polyn.ErrDifferentSolvers`. |
| A direct clone taken before one or more referenced IDs entered the source namespace | Reject with `polyn.ErrVariableNotInClone`. |

“Direct clone” refers to the immediate source of the destination's `Clone()`
call. To branch a trial, clone the trial and rebind its handles to the branch;
do not rebind the original template handles directly to that grandchild. No
automatic ancestry traversal or sibling-to-sibling mapping is supported.

The eligibility check uses the high-water mark captured at cloning time, not
the destination's current high-water mark. If source and clone both allocate ID
17 after the copy, those variables are unrelated. Growing the destination until
it contains that number must not make a later source handle eligible to rebind.
An expression constructed later from IDs already included in the snapshot is
eligible; the time of handle construction itself is not the criterion.

Normal expression arithmetic continues to reject mixed solver instances. The
explicit `Rebind()` operation is the only new permission to change association.
Start fresh `Constraints` or `PointConstraints` chains on the resulting handles;
chain-local errors and partially executed chains are not cloned or rebound.
Equations already accepted from a chain are still part of the solver state and
are copied by `Clone()`; cloning does not erase that successful prefix.

##### Errors and failure results

Errors support `errors.Is`, retaining existing source-handle errors where
applicable. `ErrVariableNotInClone` is a sentinel in `polyn`.

| Operation / condition | Error |
| --- | --- |
| `Clone()` on a nil solver | Existing `polyn.ErrNilSolver`. |
| `Clone()` on an uninitialized solver | Existing `polyn.ErrInvalidSolver`. |
| Any `Rebind()` with a nil or uninitialized target | Existing `polyn.ErrNilSolver` or `polyn.ErrInvalidSolver`. |
| `Expr.Rebind()` on a zero or otherwise invalid expression | Existing `polyn.ErrInvalidExpression`, or the error already carried by the expression. |
| `Point.Rebind()` on an invalid point | Existing point/expression validation errors, including `polyn.ErrInvalidPoint` or `polyn.ErrDifferentSolvers` for mismatched coordinate solvers. |
| `Box.Rebind()` on a nil or invalid box | Existing `boxeq.ErrInvalidBox`. |
| Incompatible source and destination solver identities | Existing `polyn.ErrDifferentSolvers`. |
| Referenced variable missing from the direct-clone snapshot | `polyn.ErrVariableNotInClone`, wrapped with the variable ID. |

`Clone()` and `Box.Rebind()` return nil on failure; expression and point rebinding
return their zero value and an error. A rebinding failure changes neither solver,
allocates no IDs, submits no equations, and leaves the original handle unchanged.
These operations do not solve new equations, so they do not introduce a new
inconsistent-equation error path.

##### Trial usage

Assume `main` and `notes` refer to boxes in `base`, whose permanent equations
include the anchors and relationship from stage 1. This illustrative helper
returns the resolved main box after supplying the trial's notes height:

```go
func resolveMain(base *polyn.LinEqSolver, main, notes *boxeq.Box,
    notesHeight float64) (boxeq.SolvedBox, error) {
    trial, err := base.Clone()
    if err != nil {
        return boxeq.SolvedBox{}, err
    }
    trialMain, err := main.Rebind(trial)
    if err != nil {
        return boxeq.SolvedBox{}, err
    }
    trialNotes, err := notes.Rebind(trial)
    if err != nil {
        return boxeq.SolvedBox{}, err
    }
    if err := trialNotes.Constrain().Height(notesHeight).Err(); err != nil {
        return boxeq.SolvedBox{}, err
    }
    return trialMain.Geometry()
}
```

The example assumes all other necessary geometry is already determined. General
trials still perform preferred completion and geometric validation. For another
branch, clone `trial` and rebind `trialMain` and `trialNotes` to that direct clone.

The page-template adapter rebuilds its `FrameID`-to-box map with `Rebind()` after
each solver clone. Frame IDs and bulk mapping stay in `pagelayout`; neither solver
package gains a frame registry. The same procedure can take a private snapshot
of the loader's construction system before retaining it as the template base.

##### Identity implementation and concurrency guarantees

The implementation uses a private identity token per solver. A clone records its
immediate source's identity token and the captured high-water mark, and receives
its own distinct token. Tokens are allocated locally, without global numbering
or a global registry, and do not retain the source solver itself. The exact
private representation is an implementation detail; the compatibility rules
above are the public contract.

The concurrency guarantee is deliberately limited:

- Multiple `Clone()` calls may run concurrently against an initialized source
  that nobody modifies. Cloning is read-only with respect to that source.
- `Clone()` does not freeze the source, synchronize writers, or provide an atomic
  snapshot during mutation. No equation submission, variable reservation,
  resolver replacement, or other source mutation may overlap cloning.
- `Rebind()` does not mutate either solver or its input handle. It may read the
  unchanged template source for independent trials, but must not race mutations
  of either involved solver or the input handle. Destination use remains
  sequential within each trial.
- Independent clones may be used concurrently. Operations on any one mutable
  trial solver, including ordinary queries, retain the sequential-use contract.
  Explicitly sharing user-supplied resolver state adds the caller's own
  synchronization responsibility.

The future published template must keep its private base unchanged and safely
publish the completed loading state. Clone/rebind regression tests include
concurrent reads of an unchanged base and independent trial mutation under the
race detector; this does not permit concurrent mutation of a shared source.

#### Bounds and preferred geometry

Extend the template CSS profile for `min-width`, `min-height`, `max-width`, and
`max-height`. Reuse `w3c-dom` checked values and existing declaration auditing,
including losing and nonmatching declarations. Preserve source locations and
original error causes; do not duplicate CSS parsing in the constraint loader.

`layout.ResolveFixedGeometry` remains the source of CSS preferred rectangles.
Its current input/output does not apply min/max bounds: `ComputedStyle` has no
such fields. Retain and check bounds in the template adapter without adding
page-composition policy to the CSS core.

**Proposed initial bounds profile:**

| Property | Accepted initial forms | Adapter meaning |
| --- | --- | --- |
| `min-width`, `min-height` | Nonnegative absolute lengths; `auto`. | An explicit numeric lower bound, or no additional numeric minimum for `auto`. |
| `max-width`, `max-height` | Nonnegative absolute lengths; `none`. | An explicit numeric upper bound, or no explicit maximum for `none`. |

These keyword defaults match the existing checked-style defaults. Existing
supported CSS-wide values continue through the cascade. Percentages,
font-relative lengths, and intrinsic sizing keywords remain outside this
initial extension even where the shared parser recognizes them. These profile
choices are proposals, not newly agreed general CSS behavior.

The current template profile is content-box based. Bounds therefore constrain
receiving content dimensions; convert a content-size requirement to the symbolic
border dimension by adding resolved padding and border exactly once. After
solving, derive the content rectangle and check its bounds. Both border and
content dimensions must remain finite and strictly positive. A numeric minimum
of zero supplies no positive shrink target and does not permit a zero-height
frame. An omitted maximum supplies no finite search ceiling by itself.

**Proposed rejection policy:** report contradictory numeric bounds, such as a
minimum greater than a maximum, instead of silently repairing them. Never publish
a default outside its bounds or silently clamp its solved coordinates afterward.
Whether to try another preferred completion before reporting failure is an open
question described below.

#### Loading sequence and default resolution

**Proposed sequence:**

1. Parse and discover all templates and frames, assigning stable IDs and source
   mappings.
2. Audit declarations and style each template in isolation; validate the
   supported values and compute CSS preferred geometry, edges, and bounds. Load
   shrinking directives into separate template metadata under their eventual
   authoring contract.
3. Invoke the optional constraint-loader with source and computed frame data.
   Check every construction/submission error, including each fluent chain's
   `Err()`. A loader must return an error after a failed submission rather than
   publish a system that may have been partially modified.
4. For a constrained template, validate frame associations and take an independent
   private snapshot as the base. For a no-constraints result, retain the existing
   fixed-geometry path.
5. For a constrained template, clone the base and complete its unresolved geometry
   from CSS preferences. Extract and validate the resulting default arrangement.
   Do not perform content shrinking at loading time; no page content is selected.
6. Publish the complete immutable catalog only if the entire collection passes.

For flexible templates, checks of the joint arrangement apply to the resolved
default; the raw CSS preferred positions need not already satisfy newly loaded
relationships. CSS inputs must still satisfy the supported loading profile.

In the stage 1 example, completing a default clone with the preferred notes
height 145 determines the main height and notes top. The saved base still has
neither height fixed. A page trial can independently supply notes height 85.
The successful default clone is not the starting point for page trials.

#### Completion from preferred geometry

**Agreed method:** after mandatory requirements have propagated, complete the
remaining geometry from preferred values, one choice at a time. This applies to
the default clone during loading and, after content-driven sizing, to each trial
clone. Numeric frame descriptions may start at default widths and heights while
the corresponding solver variables are still unresolved.

The completion procedure must:

1. Determine which geometric quantities still need values after propagation.
2. Select a preferred width, height, or position according to a defined order,
   accounting for existing equations.
3. Add that choice as an equality in this clone and propagate it before choosing
   another quantity. Never overwrite a solved coordinate.
4. Continue until all required frame coordinates can be extracted, then validate
   the completed geometry. Report failure if the selected completion policy
   cannot produce a valid complete arrangement.

The preferred values for a dimension and all its endpoints must not be inserted
unconditionally together. Resolving one quantity may determine several others
whose resulting values differ from their CSS preferences.

**Open ordering and query questions:** the order is part of layout behavior, not
an implementation accident of map iteration or solver pivot selection. Also,
numerically unknown endpoints can have an already-fixed difference. Current
`Expr.Value()` does not reduce dependencies, so a false result does not establish
that a width or height is free to take its preferred value. Decide how completion
recognizes implied dimensions or tests a prospective choice without corrupting
the current trial. No new query API is assumed to exist yet.

**Open fallback policy:** a locally chosen preference may prevent a valid result
even when another completion would work. For example:

```text
width(A) + width(B) = 100
preferred width(A) = 80
minimum width(B) = 40
```

Choosing A's preferred width resolves B to 20 and violates its bound; A = 60,
B = 40 is feasible. A failed completion therefore does not prove the hard
relationships or content requirements infeasible. Decide whether the supported
candidate family tries other completions, backtracks through preference choices,
or rejects only that defined completion. Specify the same distinction for a
loading-time failure to find valid default geometry.

Alternative choices require another clone of an unmodified state or a rebuild
from the base plus accepted trial requirements. Solver submissions do not promise
rollback, and there is no equation removal API. Do not relax a hard relationship
to rescue a preference. This procedure adds no inequality solver or automatic
soft-constraint optimizer; bounds remain external checks.

#### Default validation and publication

Validate the default's finite values, positive border and receiving dimensions,
configured bounds, page containment, nonoverlap, and consistent edge offsets.
Use checked conversion from solver `float64` to layout `float32` geometry, and
validate the numeric rectangles that will actually be published. Preserve
existing containment/nonoverlap tolerances without relaxing strict positivity;
check that conversion has not materially broken required relationships.
This introduces no unit convention into `boxeq`.

The CSS preference snapshot and resolved default may differ. **Proposed
publication contract:** retain the former as template metadata and expose
the validated default through the existing numeric frame descriptions. Exact
inspection APIs remain open. Fixed templates continue to expose the same
geometry. Keep the resolution core independent of root pagination and content
types so stage 3 can reuse it with content-driven trial requirements. Discard the
default trial after extraction while retaining the unchanged private base. An
underdetermined base is expected; unresolved published default geometry is not.

Loader failures and definition/default failures must preserve all-or-nothing
publication. **Proposed diagnostic contract:** wrap loader errors in the existing
`LoadError` structure with template/frame source identity and the original cause
preserved for `errors.Is`/`errors.As`. Identify affected references or unresolved
quantities where possible, and distinguish contradictory mandatory equations
from failure of the chosen preference-completion policy. Exact diagnostic stages
and codes remain open; do not invent HTML line locations when only source node
paths are available.

Default resolution does not settle how a later empty secondary frame chooses
a smaller positive target. **Proposed empty-frame fallback:** if no positive
shrink target is configured, retain the preferred height. Do not synthesize an
epsilon-sized receiver. This fallback remains unagreed, and any such candidate
would still have to satisfy all relationships and bounds.

**Proposed acceptance tests:**

- Nil/empty loaders preserve existing fixed-template geometry; file-loading
  wrappers pass the option through and retain their existing error behavior.
- Successful loading invokes each frame exactly once in deterministic order;
  later inspection and resolution do not reinvoke the loader.
- Source lookup respects template scope, including repeated HTML IDs across
  templates, and references to later frames work.
- Mutating loader-owned boxes, solver state, or returned metadata after loading
  cannot change the retained base or numeric default geometry.
- Clones preserve hard solutions, dependencies, and allocation state without
  sharing mutable polynomial maps or unintended callback state. Corresponding
  box handles address cloned variables without allocating new ones.
- Rebinding accepts the same solver and eligible direct clones, and rejects
  unrelated solvers, siblings, ancestors, indirect descendants, and IDs allocated
  after the snapshot. Include the case where source and clone subsequently
  allocate the same numeric ID, and verify explicit rebinding at each generation.
- Expression, point, and box rebinding leaves original handles unchanged, preserves
  symbolic meaning and constant independence, and returns the documented nil/zero
  failure results with errors recognizable through `errors.Is`.
- Concurrent cloning of an unchanged base, with rebinding for independent trials,
  passes race checks. Mutating one resulting solver cannot change any other.
  Cloning calls no resolver methods; installing a resolver afterward does not
  replay already solved values.
- Default completion and failed trials leave the base unchanged. Different
  trials can choose different heights without inheriting default equalities.
- Bounds use checked values, audit losing/nonmatching declarations, and apply to
  content dimensions with padding/border translated exactly once.
- The coupled-height example resolves from preferences for the default and from
  a measured height for a trial, while retaining the original CSS preferences.
- Completion respects implied dimensions and a documented order; a rejected
  preferred choice is not reported as proof that all completions are infeasible.
- Contradictory mandatory systems, invalid frame associations, nonfinite values,
  invalid bounds, and failure to obtain a valid complete default produce no
  partial catalog. Zero receiving height is rejected even with a zero minimum.
- Loader failures preserve their original causes and identify the frame; an
  unsuccessful load cannot modify any previously returned catalog.

### Stage 3: Clone, size, and complete geometry for each trial

**Agreed lifecycle:** each constrained trial clones the saved base, supplies
content-driven requirements according to the template's directives, and completes
remaining geometry from preferences. Reuse stage 2's cloning, completion,
extraction, and validation support. Unconstrained templates continue along the
existing fixed-geometry path.

**Proposed location:** alongside template geometry, with no dependency on root
pagination or content types. The composer measures selected material and supplies
numeric requirements for one alternative; the adapter returns detached frame
descriptions. The precise public boundary is still open.

For a constrained trial:

1. Initialize numeric frame descriptions from default geometry and clone the
   template's base solver, obtaining corresponding box handles. The numeric
   defaults do not automatically become solver equalities.
2. Select content alternatives and measure the dimensions requested by the
   template's sizing directives. Required measurement inputs, such as notes
   width, must be known for that alternative before measuring height.
3. Translate content-size requirements to border dimensions and add them to the
   clone. Prefer a dimension equation over independently moving corners: the
   permanent anchors determine which edges move. Inspect every chain's `Err()`.
4. Let those requirements propagate, then complete unresolved geometry from
   preferences under the defined ordering and fallback policy.
5. Extract complete border geometry, derive content rectangles, and validate the
   actual numeric geometry supplied to final fitting.
6. Return copied frame descriptions retaining IDs, flow names, paint, and source
   references. Final content fit and anchor validity are checked by the composer.

For vertical shrink-to-fit at a fixed width, the receiving height must accommodate
the measured selected content and any numeric lower bound. If the content exceeds
the upper bound, lowering its required height does not make it fit; another
content prefix or geometry alternative is needed. Empty frames must still have
positive receiving height under an explicit policy. Shrinking directives do not
override permanent equalities: incompatible requests are detected on the clone.

Discard failed alternatives with their solvers. Trying another preferred
completion may use another clone of the appropriate earlier state; no rollback
API is assumed. Neither the base nor an earlier candidate is modified. Published
pages retain no solver, expression, or constraint-chain handles.

Handle conversions at the existing module boundaries, with finite/range checks.
Do not introduce a unit policy into `boxeq` as part of this stage.

**Proposed acceptance:** coupled heights and shared boundaries resolve correctly;
shrinking honors content requirements and bounds; edge translation occurs once;
completion failures are meaningful; repeated trials can choose different sizes
without sharing mutable state or invoking the loader again.

### Stage 4: Reuse geometry validation for candidates

Reuse the default-geometry checks established in stage 2 so candidate geometry
is checked for finite values, positive border/receiving dimensions, configured
bounds, page containment, nonoverlap, and consistent content offsets.

Validate the geometry actually supplied to fitting, including narrowing from
solver `float64` values to layout `float32` rectangles. Existing containment
tolerances must not make a zero-height receiver acceptable. Check that numeric
conversion has not materially broken required relationships.

**Proposed failure distinction:** invalid definitions or missing required
configuration are errors. A completed arrangement violating bounds is invalid;
a chosen content-size requirement contradicting permanent equations makes that
specific requirement infeasible. Failure after a preferred-value choice alone
does not establish that the underlying content trial has no valid completion.
The completion/search policy determines which alternatives remain to be tried.
Unsupported behavior, numeric failure, cancellation, and work limits must not
be silently classified as infeasibility. Exact result/error types remain open.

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
4. Honor the template's separate shrinking directives and generate numeric sizing
   requirements from selected content, preferred sizes, and permitted limits.
5. Clone the base for each geometry alternative, add its requirements, and complete
   from preferences. Check chosen fragments against the actual receiving geometry.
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

The supported finite candidate family, including any alternative preferred
completions, must have an explicit contract. Exhausting a work limit remains a
limit outcome. If choices are pruned heuristically, report that limitation
explicitly instead of claiming complete `NoFit` enumeration. One failed preferred
completion is not evidence that every completion is infeasible.

Extend `PageAssessment`, `LossPolicy`, and `Score` to represent deviation from
preferred geometry. **Proposed initial measure:** a nonnegative, normalized
dimension-deviation component. Its precise formula, scope, and coefficient are
open. Existing carry, split, underfill, and main-progress behavior remains in use.

Score with resolved dimensions and freeze those same rectangles into the
selected `PageFrame`s. Rendering must not revert to the catalog's default geometry.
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

Aspect-preserving illustration sizing can use a known ratio as a linear equation
on content dimensions, as described in stage 1. Choosing the scale, handling
natural size and enlargement, and fitting other flows at changed widths still
require explicit candidate policies. A ratio alone does not determine a size.

## 4. Open questions and proposed defaults

The following are not settled by the design note or this plan.

| Question | Proposal or constraint on the decision |
| --- | --- |
| Adopt the proposed constraint-loader interface? | Stage 2 specifies [`LoadOptions.Constraints`, `ConstraintLoader`, `ConstraintSession`, and `ConstraintSystem`](#proposed-public-interfaces), with `BeginTemplate`, source-ordered `LoadFrame` calls, and `Finish`. Nil sessions/results without errors explicitly select existing fixed-template behavior. These signatures and lifecycle choices remain proposals. |
| How much source access does the loader need? | Proposed [`ConstraintInput` and `SourceNode` methods](#proposed-input-and-source-access) provide borrowed read-only access to the original collection, template-scoped frame/HTML-ID lookup, and preferred numeric frame data. Finalize source traversal/text conventions and any notation-specific profile extensions. |
| How is the saved base protected in the template adapter? | The [proposed ownership protocol](#proposed-ownership-and-cloning-protocol) snapshots the loader result with `Clone()` and `Rebind()`, then clones/rebinds the private base for defaults and trials. Generic primitives are implemented; adapter ownership and safe publication remain proposed and unimplemented. Concurrent cloning requires an unchanged base and does not synchronize writers. |
| Which loader diagnostic stage and codes are exposed? | The [proposed error contract](#proposed-loader-error-semantics) preserves callback and solver causes, attaches template/frame source context, and prevents partial publication. Finalize stable stage/code names within the existing `LoadError` machinery. |
| In which order are preferred values introduced? | Define frame/axis order and priority among dimensions and positions. Reconsider unresolved geometry after every equation; do not use incidental map or pivot order. |
| How does completion recognize an already-implied dimension? | Current `Expr.Value()` is insufficient when endpoints remain unknown. Decide on constraint-aware queries or isolated trial choices before implementing completion. |
| What happens when a preferred completion violates bounds? | Decide alternative completions/backtracking and their limits, both at loading and during page trials. A failed preference is not proof of infeasibility; the policy must preserve truthful `NoFit` outcomes. |
| How are shrinking directives authored and represented? | They belong to page-template metadata, separately from the constraint-loader's equations. Define axis-specific behavior, defaults, and validation without introducing another expression language. |
| What if shrinking is requested without a constraint system or against fixed geometry? | Preserve the agreed no-constraints behavior. Specify validation/diagnostics for incompatible directives; never silently replace a hard equality or infer flexibility from merely configuring a loader. |
| How are preferences and resolved defaults exposed? | Proposed retained CSS targets in template metadata, with validated default rectangles in existing `FrameInfo` inspection. Exact additional inspection APIs remain open. |
| How does an empty frame obtain a positive target when no positive lower target is given? | Proposed fallback: retain preferred height. No invented universal minimum. |
| What bounds profile and conflict policy are supported? | Proposed absolute nonnegative limits, `auto` minima, and `none` maxima on content dimensions; reject contradictory limits and never publish invalid geometry. Finite exploration ceilings are a separate decision. |
| How is an aspect-preserving illustration scaled? | A known ratio is a linear equality, but natural-size preference, enlargement, and the chosen scale need a policy. A ratio discovered from selected content belongs to the trial. |
| Which candidate family is completely enumerated? | Define main breakpoints, secondary cutoffs, geometry variants, alternative completions, and enumeration order. Keep `NoFit` truthful. |
| Are fixed-width vertical layouts the first delivery scope? | Recommended staging; width alternatives follow rather than being silently approximated. |
| What is the geometry-deviation score? | Proposed nonnegative normalized dimension measure; formula, participating frames, and coefficient require agreement/calibration. |
| What is the adapter's package/API boundary? | Keep it independent of content and root pagination; exact location and signatures are not fixed. |
| How are values converted between the solver and layout APIs? | Respect existing contracts and checked conversion; discuss units separately without imposing them on `boxeq`. |
| Which numeric failures reject a candidate versus abort the attempt? | Distinguish genuine infeasibility from invalid programs, unsupported behavior, and execution failures. |

For stages 1 and 2, review the proposed loader signatures, lifecycle, ownership,
source access, and diagnostics, and finalize preferred-completion rules and the
bounds profile before implementing the affected behavior. Documenting the API
does not settle these proposals. The loader's equations already decide hard
geometry; a second fixed/flexible mask is not a prerequisite. Default resolution
on a clone belongs to stage 2. Shrinking-policy details and the finite candidate
family must be settled before their later integration, while preferred-completion
failures already need a defined loading-time outcome.

## 5. Proposed verification and completion criteria

Add tests with each implementation stage, rather than postponing them until
integration is complete:

- Fixed templates preserve their existing geometry and selection behavior.
- Constraint loading is optional, deterministic, template-scoped, and performed
  only during loading. A nil or no-constraints result preserves the existing
  frame-filling path; source information and callbacks are not retained.
- Session tests cover one `BeginTemplate`, source-ordered frame hooks with all
  boxes available for forward references, and one `Finish` after success. Nil
  sessions skip frame hooks and `Finish`; frame errors skip subsequent hooks and
  `Finish`. An error takes precedence over any simultaneously returned value.
- Nil loaders and successful nil session/result returns follow the unchanged
  fixed-template path. A non-nil alignment-only system takes the constrained
  path; a non-nil result with a nil solver is rejected.
- Result validation rejects missing/extra frame IDs, invalid solvers or boxes,
  and boxes associated with the wrong solver. Frame lookup stays template-local
  when templates reuse HTML IDs. Source views refer to the original collection,
  not a styling clone; copied input metadata cannot mutate loading state.
- The saved base may be underdetermined; the published default geometry must be
  complete and valid. Resolve the default on a clone without fixing its preferred
  dimensions in the base.
- Solver clones and corresponding handles preserve hard equations and variable
  identities while isolating dependent maps, solved maps, allocations, and any
  mutable callback state. Neither loader-held aliases nor one trial can alter
  the saved template or another trial.
- Adapter tests exercise loader system to private base to default/trial clones,
  rebinding from the immediate source at each step. Mutating loader-held solver,
  box, or map references after loading cannot affect the catalog; modifying a
  default clone cannot fix preferences in the base. Loader resolvers are absent
  from snapshots and trials.
- Direct-clone and snapshot-ID checks prevent accidental correspondence between
  branch-local variables with the same number. Rebinding adds no equations or
  variable IDs and has the specified failure results and error identities.
- Race checks cover concurrent cloning of a stable base and independent trial
  use. The contract does not permit concurrent mutation of a cloning source or
  concurrent operations on one mutable trial solver.
- Preferences, permanent equations, and shrinking directives remain separate.
  Numeric metadata is copied on input and inspection.
- Preferred completion has a deterministic tested order, respects implied
  dimensions, and implements the chosen fallback policy. Rejection of one
  completion is not reported as exhaustive infeasibility.
- Loader, cloning, and completion failures preserve diagnostic causes and publish
  no partial catalog or page.
- Callback failures carry the specified template/frame source context and remain
  discoverable with `errors.Is` and `errors.As`; clone/rebind failures retain
  their original errors. Partial construction or snapshot failures leave no
  published result and do not change an earlier catalog.
- Border/padding offsets are accounted for exactly once.
- Coupled heights solve when relationships precede individual dimensions. Two
  independent trials can shrink notes differently from the same saved base.
- Shrinking uses selected-content measurements at the relevant width, honors
  bounds, and never changes an already-fixed solver value.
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
because a module is listed here. The generic clone/rebind implementation in
`arithm` includes executable examples and regression tests; run
`go test -race ./...` for its concurrency checks. This does not mark any
page-layout integration stage complete.
