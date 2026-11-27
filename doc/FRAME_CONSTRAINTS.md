# Frame Constraints for Flexible Page Templates

## Purpose

This note summarizes the **agreed design findings** for adding modest, constraint-based flexibility to page frames in `pagelayout`, using the existing CSS-sized template model and a lightweight equation solver such as `arithm/polyn`.

It is intended as a **handover document for a coding agent**. It is **informational only**. It captures the final model and the reasoning behind it, without prescribing exact implementation steps.

---

## Scope and Design Goal

The goal is **not** to build a full general-purpose constraint layout engine and **not** to implement document-global pagination.

The goal is to improve page composition pragmatically by allowing **bounded frame flexibility on individual pages**, especially where:

- a main flow competes with one or more secondary flows,
- secondary content is activated by anchors in the main flow,
- secondary frames can shrink toward the size of their placed content, subject to their permitted minimum and strictly positive receiving height,
- released or consumed space can be transferred to the main frame,
- page selection can choose among a small number of locally valid alternatives.

The most important examples are:

- footnotes,
- sidenotes,
- figures,
- other anchored secondary content.

The design therefore aims at a **local page optimization model** with limited search and explicit trade-offs.

---

## Core Design Decision

A placed anchor in the main flow should **not** imply that all corresponding secondary material must be placed on the same page.

Instead, the model distinguishes:

1. **Activation** — an anchor makes secondary material eligible.
2. **Placement** — only some eligible material may be selected for the current page.
3. **Deferral** — the remainder stays pending for subsequent pages.

This is the key conceptual move that keeps the system pragmatic and typographically useful.

It allows the compositor to:

- keep as much main body text as possible on the current page,
- place only the first secondary item,
- defer a second figure or footnote,
- split a secondary item when the item’s rules allow splitting,
- evaluate whether the resulting page is preferable despite the penalty for deferral or splitting.

---

## Why This Decision Was Chosen

### 1. Activation and same-page placement are different concerns

A page may legitimately contain the anchor for a secondary item without containing the complete secondary item itself.

This is especially true for:

- figures, which are often deferred to the next page,
- footnotes, where only a prefix may appear on the current page,
- notes or marginalia whose placement policies are softer than strict same-page inclusion.

If activation automatically required same-page placement of all activated material, page composition would often become unnecessarily rigid and would penalize main-text progression too heavily.

### 2. Frame resizing alone does not solve the composition problem

If the main frame is first filled at default size, then secondary content is fitted, and then the secondary frame is shrink-to-fit and transferred back to the main frame, a **feedback trap** can occur.

A larger main frame may admit another anchor, which increases secondary demand, which then shrinks the main frame again, which may make that anchor disappear, and so on.

This is not merely a technical nuisance; it shows that repeated relayout seeking a fixed point is not a reliable model.

### 3. The real decision is a local allocation problem

The page composer is not trying to “make all activated material fit”. It is solving a page-local allocation problem:

- How much main-flow content should this page carry?
- Which eligible secondary items should this page also carry?
- How much secondary material should be deferred?
- How should the available page geometry be divided between frames?
- Which locally valid combination gives the best trade-off?

That is a much better fit for the existing `pagelayout` philosophy than a convergence loop.

---

## Recommended Conceptual Model

### Main idea

A page candidate is defined by **three coupled but separate choices**:

1. a **main-flow breakpoint**,
2. a **secondary-flow cutoff** for each relevant secondary flow,
3. a **resolved frame geometry** that satisfies the template’s linear relationships and min/max bounds.

The candidate is then:

- geometrically resolved,
- compositionally validated,
- scored by the page-loss / page-quality mechanism,
- compared to alternative candidates.

### Geometry remains a separate concern

The equation solver is responsible only for **frame geometry relationships** such as:

- stacked heights summing to a page total,
- adjacent widths summing to a total width minus gutter,
- shared boundaries between frames,
- simple linear dependencies among frame positions and sizes.

It should **not** be responsible for:

- anchor semantics,
- flow activation,
- deferral rules,
- split policies,
- page-quality scoring,
- global optimization.

This keeps the solver small and appropriate to scope.

### Keep `boxeq` unchanged

`arithm/boxeq` remains a model of axis-aligned rectangles and linear
relationships. It does not gain CSS fields, border/padding semantics, a separate
content-box type, or frame-positivity enforcement. These concerns belong to the
page-layout integration.

### Border and content geometry belong in the page-layout adapter

The adapter uses one symbolic box for each frame's **border rectangle**. The
template supplies resolved border and padding values, and the adapter derives
the receiving **content rectangle** from those values and the solved geometry.

For example:

```text
contentLeft   = borderLeft + leftBorder + leftPadding
contentTop    = borderTop + topBorder + topPadding
contentWidth  = borderWidth
                - leftBorder - leftPadding - rightPadding - rightBorder
contentHeight = borderHeight
                - topBorder - topPadding - bottomPadding - bottomBorder
```

A requirement derived from fitting content becomes an ordinary equality on the
existing symbolic box:

```text
verticalEdges = topBorder + topPadding + bottomPadding + bottomBorder
borderHeight = requiredContentHeight + verticalEdges
```

Frame-to-frame gaps use the outer border boundaries; fitting receives the
derived content rectangle. The adapter performs this translation explicitly,
so content dimensions and outer frame dimensions are never silently mixed.
No second symbolic box or extension of `boxeq` is needed. This geometry
convention does not establish a unit convention for `boxeq`.

---

## CSS-Side Extension: Bounded Flexibility

Frames are currently specified in CSS sizing. The agreed extension is modest:

- treat the CSS size as the **default or preferred frame size**,
- allow optional `min-*` / `max-*` bounds,
- interpret those bounds as the permitted leeway for the page template.

Typical examples:

```css
#main {
    height: 190mm;
    min-height: 170mm;
    max-height: 220mm;
}

#footnotes {
    height: 45mm;
    min-height: 5mm;
    max-height: 65mm;
}
```

The example's minimum is illustrative, not a universal minimum frame height.
**Zero-height frames are not permitted.** Both the border-box height and the
derived receiving-content height must be finite and strictly positive. A
positive border height alone is insufficient if border and padding consume the
entire receiving height. This rule applies even when a frame receives no content
and independently of whether an explicit lower bound is configured.

An empty secondary frame still occupies positive space. It may shrink to its
permitted positive minimum, releasing the remaining space to the main frame;
deferring all its content does not collapse it to zero height.

The equation solver solves linear equalities only. Min/max and strict-positivity
checks are performed at the candidate-evaluation layer. No inequality-solving
capability is added to `polyn` or `boxeq`.

---

## Recommended Candidate Semantics

For every secondary flow, distinguish the following states:

- **Eligible** — activated by anchors already placed, or already pending from previous pages.
- **Scheduled** — selected to be attempted on the current page.
- **Fitted** — successfully composed within the current page’s resolved secondary frame.
- **Pending** — still remaining for future pages.

This avoids a common mistake: **eligible** must not be mistaken for **must fit now**.

---

## Validation Principle

A candidate page is valid only if all of the following hold:

1. The resolved frame geometry satisfies the linear relationships and all configured min/max bounds. Every frame has finite, strictly positive border-box and receiving-content heights, including empty frames; candidates with zero or negative heights are rejected.
2. The selected main-flow fragment fits its resolved frame.
3. The selected secondary fragment(s) fit their resolved frame(s).
4. Any secondary material placed on the page is legitimately activated or previously pending.
5. After final composition, anchor-dependent placements remain valid.

The last point matters because frame resizing may change the final main-flow content, which may in turn affect which anchors are actually present on the page.

---

## Recommended Treatment of the Feedback Trap

The system should avoid relying on unconstrained iterative relayout of the form:

**main fit → activate secondary → resize frames → refit main → repeat**

because this can oscillate.

Instead, the better model is:

- generate or retain a small number of meaningful main-flow alternatives,
- determine the set of eligible secondary material for each alternative,
- explore a small number of secondary placement alternatives,
- resolve frame geometry for each candidate,
- validate and score each candidate,
- select the best local page outcome.

This turns unstable feedback into a bounded candidate-selection problem.

See the diagram:

![Candidate evaluation model](assets/candidate_evaluation.svg)

---

## Search Space: Keep It Small and Structured

The design should remain intentionally pragmatic.

A full combinatorial search is not required.

The search can stay small because:

- secondary flows are ordered,
- the relevant choice is usually a **prefix** of a secondary flow,
- only a small number of main-flow breakpoints are typographically meaningful,
- many alternatives are ruled out immediately by bounds or fit checks,
- the existing page-attempt / page-loss machinery already provides a local decision framework.

Meaningful secondary alternatives often include only:

- place all scheduled secondary items,
- defer the last one,
- place a splittable prefix of the last one.

For many practical cases, that is sufficient.

---

## Template Flexibility Should Be Modest

The intended flexibility is **bounded leeway**, not free-form geometric optimization.

A template should still have a clear preferred geometry. Adjustment exists to absorb local variation, not to redesign the page.

This yields several benefits:

- preserves the template’s typographic identity,
- keeps the equation system simple,
- limits the number of candidate geometries,
- avoids excessive differences between pages,
- reduces implementation complexity.

A small penalty for deviation from the default frame geometry is therefore reasonable.

---

## Page-Quality Trade-Offs

The selected page candidate should be evaluated by a page-quality function or page-loss policy that can weigh at least the following aspects:

- progress of the main flow,
- amount of deferred secondary material,
- penalties for splitting a secondary item,
- penalties for shifting a secondary item to the next page,
- penalties for deviating from the default template geometry,
- penalties for excessive whitespace or poor page fill.

The important design insight is that **deferral is not failure**. It is often the right typographic choice.

A good page may therefore be one that:

- keeps more main text,
- fits only the first figure or first footnote,
- defers the second,
- slightly adjusts frame sizes,
- and receives a lower overall penalty than the alternatives.

See the trade-off diagram:

![Main-vs-secondary trade-off](assets/main_vs_secondary_tradeoff.svg)

---

## Recommended Boundary of Responsibility

### The equation solver should do

- solve linear equalities between frame dimensions and positions,
- help resolve shared boundaries,
- compute a final frame geometry snapshot for a candidate page.

`boxeq` retains its existing rectangle model. CSS interpretation, content/border
translation, min/max checks, and strict-positivity policy remain outside it.

### The page-layout adapter should do

- represent each frame's border rectangle with one existing `boxeq.Box`,
- use the template's resolved border and padding values,
- translate content-size requirements into linear equations on that box,
- derive receiving content rectangles from solved border geometry,
- supply candidate-specific geometry without mutating the template catalog.

### The page composer should do

- determine main-flow candidates,
- determine activation of secondary material,
- choose scheduled secondary prefixes,
- validate configured geometry bounds and strictly positive border/receiving heights,
- validate fit and anchor legitimacy,
- compare candidates using page quality or page loss.

### The template definition should express

- default frame sizes,
- optional min/max bounds,
- linear dependencies among frame sizes and positions,
- the existence and role of main and secondary flows.

This separation keeps the system understandable and prevents the geometry solver from taking on typographic semantics.

---

## What This Achieves

This approach provides a useful middle ground:

- more capable than fixed CSS-sized frames,
- much simpler than a global page optimizer,
- more typographically realistic than “all activated content must fit now”,
- compatible with local page search,
- compatible with an existing linear-equation solver,
- consistent with the project goal of pragmatic improvement over existing solutions.

In short:

> A page should be treated as a **local resource-allocation problem** among competing flows, with modest template flexibility and bounded search, rather than as a fixed-point resizing problem or a global optimization problem.

---

## Illustrations Included

- `assets/candidate_evaluation.svg`
- `assets/main_vs_secondary_tradeoff.svg`
- `assets/feedback_trap.svg`

The last diagram is included for reference because it illustrates the oscillation problem that the final model is designed to avoid.

![Feedback trap](assets/feedback_trap.svg)

---

## Short Final Recommendation

Use the existing page-composition and local page-selection architecture as the primary decision layer.

Add bounded frame flexibility by:

- interpreting CSS sizes as defaults,
- permitting `min-*` / `max-*` bounds,
- resolving border-frame geometry with linear equalities through the unchanged `boxeq` model,
- deriving receiving content geometry in the page-layout adapter,
- requiring strictly positive border-box and receiving-content heights, including for empty frames,
- evaluating a small number of main-flow and secondary-flow cutoffs,
- allowing deferral and splitting of secondary material,
- scoring candidates by local page quality.

Do **not** require convergence of iterative resizing.

Do **not** require all activated secondary material to fit on the current page.

Treat flexible page composition as a **bounded local candidate-evaluation problem**.
