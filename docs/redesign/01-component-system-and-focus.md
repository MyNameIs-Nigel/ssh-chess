# Redesign 01 — Component System & Focus

**Phase:** Redesign · **Depends on:** redesign/00 ·
**Blocks:** redesign/02, redesign/03, redesign/04, redesign/05, redesign/06, redesign/07 ·
**Parallel-safe with:** nothing (it fixes the shared visual and focus vocabulary)

## Goal

Build the pure primitives the entire redesign uses: bordered controls, tabs, badges, contextual
keybars and dialogs, plus a semantic focus model that survives reflow and asynchronous updates.
Replace "selected row index" as the interface contract with stable ids. Do this without wiring a
live screen or importing Bubble Tea into the render layer.

This is the task that turns Lip Gloss from a text-colour helper into a layout system. It does not
turn Lip Gloss into application state: focus, activation and game behavior remain explicit,
testable Go data.

## References

| File | What to preserve or replace |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Box anatomy, focus cues, region navigation, responsive and accessibility rules |
| `internal/tui/view/layout.go` | Preserve width-safe frame/layout helpers; `menuRows` is the one-line primitive this task replaces |
| `internal/tui/theme/theme.go` | Semantic styles, ASCII-only structural guarantee and one-column glyph contract |
| `internal/tui/theme/panel.go` | Exact rectangles and `ansi.Truncate`; do not reintroduce wrapping through `Style.Width` |
| `internal/tui/hitbox/registry.go` | Per-frame rebuild and last-added/topmost overlap semantics |
| `internal/tui/view/view_test.go` | Pure-view dependency guard, zero-value renders, width and ASCII assertions |
| `charm.land/lipgloss/v2` | `Style.Border`, padding, alignment, `JoinHorizontal`, `JoinVertical`, `Place`, `Layer` and `Compositor` |

## Deliverables

- `internal/tui/focus/` — semantic focus ids, regions, layout reconciliation and directional
  movement, with no Bubble Tea dependency.
- `internal/tui/component/` — pure control, tab, badge, keybar and dialog view types/renderers.
- `internal/tui/theme/` — semantic tokens and constructors for control states and connected tabs.
- `internal/tui/hitbox/` — only small helpers needed to register complete component rectangles;
  preserve the existing registry behavior.
- Tests in each owned package, including no-colour assertions and compact/wide component goldens.
- Dependency checks extending the existing pure-view guard to `component` and `focus`.

Do not convert live screens in this task. Temporary coexistence with `view.MenuItem` and
`menuRows` is expected until redesign/04 and redesign/05 move their callers.

## Spec

### Package boundaries

The dependency direction is:

```
internal/tui/theme      internal/tui/focus
          ↑                    ↑
          └──── internal/tui/component
                           ↑
                    internal/tui/view
                           ↑
                     internal/tui
```

`theme`, `focus`, `component`, `view` and `hitbox` import no Bubble Tea, wish, match, sim, store,
bot or server package. `component` may import Lip Gloss, `x/ansi`, `theme`, `focus` and `hitbox`.
`focus` imports no rendering package.

The gallery must remain able to construct components and render them from literals.

### Semantic ids

Focus and activation use stable strings, not rendered indexes:

```go
package focus

type ID string
type Region string

const (
	RegionTabs    Region = "tabs"
	RegionContent Region = "content"
	RegionDialog  Region = "dialog"
	RegionFooter  Region = "footer"
)

type State struct {
	Region Region
	Item   ID
}
```

The exact predefined ids may grow, but ids in view data must be stable and meaningful
(`"play.bot"`, `"appearance.board.ivory"`, `"dialog.confirm"`) rather than positional
(`"button-2"`).

Every activatable component carries one id. Parent views dispatch that id later; component
renderers never accept callbacks or commands.

### Focus layout

`focus` models the current rendered navigation geometry separately from pixels:

```go
type Item struct {
	ID       ID
	Region   Region
	Row, Col int
	Disabled bool
}

type Layout struct {
	Items []Item
}
```

Required operations:

- Reconcile a `State` against a newly rendered `Layout`.
- Move left, right, up or down within the current region using row/column geometry.
- Move to the next or previous non-empty region.
- Focus a requested semantic id when it exists.
- Restore the invoker after a nested flow/dialog closes.

Reconciliation rules:

1. Keep the same semantic id when it still exists, even if responsive reflow changed row/column.
2. If it disappeared, choose the nearest enabled item in semantic reading order.
3. If the region disappeared, choose the next non-empty region, then the previous one.
4. Locked explanatory controls are focusable. A truly disabled control is skipped.
5. Empty layouts return a zero focus state and never panic.

Directional movement clamps at an edge by default. It must not unexpectedly jump from the bottom
of page content into the tab strip. Region movement is explicit via Tab/Shift+Tab in redesign/04.

### Component view types

The component package owns plain data with total zero values:

```go
type Variant uint8

const (
	Ordinary Variant = iota
	Primary
	Warning
	Danger
)

type Control struct {
	ID          focus.ID
	Title       string
	Description string
	Meta        string
	Shortcut    string
	Variant     Variant
	Focused     bool
	Chosen      bool
	Locked      bool
	Disabled    bool
}

type Tab struct {
	ID      focus.ID
	Label   string
	Badge   string
	Active  bool
	Focused bool
	Locked  bool
}

type KeyHint struct {
	Key, Label string
}
```

Dialogs use the same `Control` for actions rather than a separate button type. A `Dialog` contains
a title, body, severity/variant and actions. It must render sensibly with no actions for errors
that dismiss on Escape.

Descriptions are semantic copy, not pre-wrapped lines. The renderer receives the allocated width
and wraps/truncates according to the component's contract. No component reads terminal dimensions
globally.

### Bordered controls

A primary dashboard control is an exact rectangle:

- Minimum height: 3 rows including border.
- Normal dashboard height: 4 or 5 rows according to the page's layout plan.
- Border and horizontal padding are included in the requested width.
- Title is always visible when width permits at least four interior columns.
- Description is at most two rows in the normal form and may condense to one at the compact
  breakpoint.
- Meta/status sits on the final interior row when present.
- Every output row is exactly the requested display width before the parent joins it.

The renderer may use `lipgloss.Style.Border` and padding, but content is width-fitted first with
`x/ansi`. `Style.Width` is not used to truncate unknown text because it wraps and changes height.

The theme supplies a border compatible with its existing `BorderSet`. Converting to a
`lipgloss.Border` must preserve each theme's visual identity and the one-column border invariant.

### Visual states

The same semantic states must be distinguishable in every theme:

- **Idle:** ordinary border, panel ground and body ink.
- **Focused:** accent border, focused fill or reverse video, and a one-column marker/title cue.
- **Chosen:** persistent `CURRENT`/check cue and selected treatment, independent of focus.
- **Locked:** dimmed but legible, lock cue and explanatory status; still focusable.
- **Disabled:** clearly unavailable and omitted from keyboard focus.
- **Danger:** semantic danger treatment, never used merely to make an action prominent.

Focused + Chosen and Focused + Locked are valid combinations and need explicit render tests.
Focused may not be expressed by colour alone. `ansi.Strip` of every state must still differ.

ASCII-only rendering contains no non-ASCII byte and only the attributes already permitted by the
brutalist contract. If a check/lock glyph is used, it goes through `theme.Glyph`/`Theme.Fold`.

### Tabs

Tabs form one connected strip over their body rather than isolated pills:

- Active tab has no visual bottom border between itself and page body.
- Inactive tabs retain a bottom border.
- First and last corners join the body border without doubled or missing cells.
- Full tab labels (`PLAY`, `GAMES`, `PROFILE`, `HELP`) fit at 80 columns.
- A badge is short, bounded and omitted before its tab label is truncated.
- Active and Focused remain separate states.

Use `JoinHorizontal` for rendered tab blocks after their exact widths are known. Add theme-specific
corner joining only through semantic border helpers; do not hardcode one Unicode border in the
view.

The tab renderer returns enough rectangle metadata for the parent to register one hitbox per full
tab. A tab click and keyboard tab activation later dispatch the same id.

### Badges and status

Badges are compact status, not actions. Examples are `LOCKED`, `3 LIVE`, `YOUR MOVE` and the
effective board size. They:

- Carry no hitbox of their own unless embedded in an actionable control.
- Use text as well as colour.
- Truncate before the owning title.
- Have ASCII-safe borders/glyphs.

Do not add fake live counts to production data in this task.

### Context keybar

The keybar renders `[]KeyHint` from the current focus context. It:

- Shows only commands that work now.
- Prioritizes activation, back/cancel and help; lower-priority hints drop at narrow widths.
- Uses explicit words in ASCII mode instead of relying on arrow glyphs.
- Never wraps onto an unbudgeted row.
- Is not itself a focus region unless a future task deliberately supplies actionable controls.

Key binding decisions still live in the Bubble Tea model. A component only renders the supplied
hints.

### Dialogs and composition

Dialog bodies and actions render through the same pure component system, which makes every modal a
gallery fixture in redesign/03.

The dialog renderer returns an exact panel. Composition may use Lip Gloss `Layer`/`Compositor`
instead of manual `ansi.Cut` if all of these remain true:

- The base is visibly de-emphasized.
- The dialog is centered within the actual terminal, including a centered 120-column content cap.
- Dialog actions own hit testing over the base.
- ASCII-only and Windows PTY output remain correct.
- The pure renderer still returns a deterministic string.

Do not migrate overlays merely to exercise an API. Keep the existing string compositor if the
Layer path cannot preserve those properties.

### Hitboxes

Add a helper that registers a rendered component rectangle from the same coordinates used to join
it. Requirements:

- Border cells and interior cells are all included.
- Zero or negative rectangles are ignored.
- `Data` carries the semantic `focus.ID`.
- The registry is cleared once per completed frame, not independently by each nested component.
- Dialogs register after base content and win overlap.
- Responsive reflow rebuilds boxes; no old position survives.

Board square hitboxes continue to use integer square data and are not converted to action ids in
this task.

### Tests and goldens

Unit tests cover:

- Every control-state combination in a colour theme and brutalist.
- Exact width/height at minimum, normal and long-copy cases.
- Focused/idle/chosen differences after `ansi.Strip`.
- Connected tab borders in all five themes.
- Badge and keybar truncation priority.
- Dialogs with zero, one and two actions.
- Full-rectangle hitbox bounds, overlap and Clear.
- Focus movement before and after one-column/two-column reflow.
- Focus reconciliation when an item or entire region disappears.

Component goldens are small and reviewable. Full screens belong to redesign/03.

## Acceptance criteria

- [ ] `internal/tui/focus` and `internal/tui/component` exist and contain no Bubble Tea, wish,
      match, sim, store, bot or server dependency.
- [ ] A `Control` renders as an exact bordered rectangle in every theme for idle, focused, chosen,
      locked and disabled states.
- [ ] Focus is still unambiguous after stripping colour; focused and chosen are distinguishable.
- [ ] Brutalist component output is pure ASCII and emits no colour SGR.
- [ ] Tabs render as one connected strip with active-body continuity at 80, 100 and 120 columns.
- [ ] `PLAY`, `GAMES`, `PROFILE` and `HELP` remain fully named at the 80-column floor.
- [ ] Long title, description, meta and keybar copy never wraps outside the allocated rectangle or
      emits an over-wide row.
- [ ] Reflowing the same controls between two columns and one preserves the focused semantic id.
- [ ] Removing the focused item reconciles to the documented nearest valid item without panic.
- [ ] Locked controls receive focus; disabled controls do not.
- [ ] Mouse boxes cover every cell of a control and tab, including their borders, and carry the
      same semantic id keyboard activation uses.
- [ ] Overlay hitboxes win over base controls through existing last-added semantics.
- [ ] Existing board hitbox, theme, pure-view and zero-value tests still pass unchanged.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- Splitting and persisting appearance preferences — redesign/02.
- Full dashboard and setup gallery fixtures — redesign/03.
- Bubble Tea key dispatch, screen replacement and live mouse routing — redesign/04.
- Match setup, results and live dialogs — redesign/05.
- Variable board cells — redesign/06.
- Queue, archive, spectating or other Phase 3 behavior.
- A fleet-wide shared component module.
