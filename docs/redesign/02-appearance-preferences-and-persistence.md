# Redesign 02 — Appearance Preferences & Persistence

> **Superseded in part.** This is the record of the first appearance contract: independent chrome,
> board and size, five themes in each registry. [`../redesign-v2`](../redesign-v2/README.md) PR 4
> retired the chrome as a choice (one look, Clubhouse, plus a Plain switch), replaced the board
> registry with three palettes, and added a piece style and a Labels flag, with schema v3 and a
> migration. What still stands from here: preferences are literal stored names that resolve per field
> through stored, then configured, then built-in; an unrecognised value never costs a login; and the
> in-session change applies at once and saves through the serialised, coalesced write.

**Phase:** Redesign · **Depends on:** redesign/01 ·
**Blocks:** redesign/03, redesign/04, redesign/06, redesign/07 ·
**Parallel-safe with:** nothing (it changes the render argument and session preference contract)

## Goal

Separate application chrome from the chessboard so a player can combine, for example, Parchment
chrome with the Ivory board. Add a preferred board size without making a small terminal fail.
Persist all three preferences safely, migrate existing accounts without changing how they look,
and resolve every session through one explicit fallback policy.

This task establishes appearance data and plumbing. It keeps the existing screens usable while
later redesign tasks replace their layout.

## References

| File | What to preserve or change |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Independent preferences, compatibility override and board-size meaning |
| `internal/tui/theme/theme.go` | Current monolithic `Theme`; chrome and board fields are already conceptually grouped |
| `internal/tui/theme/themes.go` | Five named identities, Ivory default, WCAG notes and ASCII piece fallbacks |
| `internal/tui/view/board.go` | Board tokens are used only in cell rendering; chrome styles must remain out of cells |
| `internal/store/migrations.go` | Forward-only transactional migrations and `PRAGMA user_version` |
| `internal/store/accounts.go` | Existing literal theme storage and read-time fallback philosophy |
| `internal/server/server.go` | `resolveTheme`, session creation and config fallback |
| `internal/config/config.go` | `CHESS_THEME` boot-time validation |
| `internal/tui/flow_test.go` | Immediate in-session theme change and fire-and-forget persistence behavior |

## Deliverables

- `internal/tui/theme/` — distinct chrome and board registries plus a composed `Appearance`.
- `internal/config/` — validated defaults for board theme and board size while retaining
  `CHESS_THEME`.
- `internal/store/` — a forward-only account migration and atomic appearance read/write methods.
- `internal/server/` — one appearance resolver used for every session.
- `internal/tui/` — session/model fields carry composed appearance; existing renderers use it
  without changing navigation yet.
- Tests for registry completeness, compatibility dominance, config validation, migration,
  fallback, session resolution and persistence.

## Spec

### Keep one package, split the concepts

Keep appearance types in `internal/tui/theme`; a second package would add import churn without
creating a useful boundary. Replace the monolithic meaning of `Theme` with three plain types:

```go
type ChromeTheme struct {
	Name        string
	Description string
	ASCIIOnly   bool

	Bg, Panel, Ink, Dim, Accent, Warn, Danger, Good Color
	Selected                                    Color
	Border                                      BorderSet
	SpacedHeadings                              bool
}

type BoardTheme struct {
	Name        string
	Description string

	LightSquare, DarkSquare Color
	LightPiece, DarkPiece   Color
	Selected, LegalMove     Color
	LastMove, CheckSquare   Color
	Pieces                  PieceSet
	Squares                 SquareStyle
}

type BoardSize uint8

const (
	SizeAuto BoardSize = iota
	SizeCompact
	SizeStandard
	SizeLarge
)

type Appearance struct {
	Chrome ChromeTheme
	Board  BoardTheme
	Size   BoardSize
}
```

Names and fields may use equivalent Go spelling, but the boundaries are required:

- Chrome owns application ground, panel, border, control and semantic text styles.
- Board owns square, piece and board-highlight presentation.
- Size is preference data; geometry remains in `view` and is implemented in redesign/06.
- An `Appearance` is a value safe to pass into pure render functions.

Do not duplicate semantic warning/danger/good colors into the board registry. Board check,
selection and legal-move colors are board semantics and remain there.

### Registries

Expose explicit registries:

```go
func ChromeAll() []ChromeTheme
func ChromeNames() []string
func ChromeByName(string) (ChromeTheme, bool)
func DefaultChrome() ChromeTheme

func BoardAll() []BoardTheme
func BoardNames() []string
func BoardByName(string) (BoardTheme, bool)
func DefaultBoard() BoardTheme

func ParseBoardSize(string) (BoardSize, bool)
func BoardSizeNames() []string
func (s BoardSize) String() string
```

Initial chrome and board registries both expose `phosphor`, `ivory`, `brutalist`, `neon` and
`parchment`, preserving current names and visual ingredients. They are independent slices; equal
names do not imply that selecting one writes the other.

`DefaultChrome()` and `DefaultBoard()` are Ivory. `SizeAuto` is the default size.

Return copies from registry functions as today. Unknown names return false; config validation
reports sorted valid values.

### Compatibility dominance

`ChromeTheme.ASCIIOnly` is a whole-frame compatibility promise. Add composed helpers on
`Appearance` so callers do not recreate its precedence:

- `ASCIIOnly()` reports `Chrome.ASCIIOnly`.
- `Fold(string)` applies the current total ASCII fold when compatibility is active.
- Chrome style constructors suppress colour when compatibility is active.
- Board style constructors suppress board colours and use ASCII piece/marker treatment when
  compatibility is active, regardless of stored `Board.Name`.

Selecting Brutalist chrome must not overwrite the stored board name. A player can leave
compatibility mode and see the board choice they previously made.

Brutalist also remains a selectable board theme for players who want its bracketed board under a
different chrome theme. In that combination only the board is bracketed; the whole frame is not
promised to be ASCII unless the chrome theme is ASCII-only.

Every glyph emitted by either registry remains one display column at compact size. Standard and
large geometry may repeat spaces/rows; they do not permit wide piece glyphs.

### Render seam

Change pure render entry points from one monolithic theme to the composed appearance:

```go
func Render(screen Screen, v any, a theme.Appearance, w, h int, reg ...*hitbox.Registry) (string, error)
func RenderBoard(v BoardView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string
// equivalent for every Render* function
```

Chrome and frame helpers consume `a.Chrome` through composed style helpers. Board-cell helpers
consume `a.Board` through composed board helpers. Apply `a.Fold` once to the completed frame.

During this task:

- Keep all existing screen structures and menu navigation.
- Keep compact 3×1 board geometry for every size value; redesign/06 makes size visible.
- Ensure choosing different board names already changes only the compact board.
- Do not retain an overload that silently reconstructs a monolithic theme at every caller. Update
  gallery/live call sites so the seam is real.

### Configuration

Keep the existing variable:

```
CHESS_THEME=ivory
```

It becomes the default **chrome** theme and remains named `CHESS_THEME` for deployment
compatibility.

Add:

```
CHESS_BOARD_THEME=match
CHESS_BOARD_SIZE=auto
```

`CHESS_BOARD_THEME` accepts every board registry name plus the sentinel `match`. `match` means:
use a board theme with the resolved chrome name when one exists, otherwise `DefaultBoard()`.
This is a resolution rule, not a stored board theme name.

`CHESS_BOARD_SIZE` accepts `auto`, `compact`, `standard`, `large`.

Unknown values fail boot and list valid choices. Empty environment values use the defaults above.
Do not add environment variables for arbitrary colours or cell dimensions.

### Database migration

The existing `accounts.theme` column remains in place and becomes the stored chrome theme. Do not
rename or copy it; keeping it is the safest backward-compatible migration.

Add migration v2:

```sql
ALTER TABLE accounts ADD COLUMN board_theme TEXT;
ALTER TABLE accounts ADD COLUMN board_size  TEXT;
```

Both are nullable. `NULL` has meaning:

- `board_theme IS NULL` — this account predates independent boards; derive it from resolved chrome
  so the upgrade does not change their current board.
- `board_size IS NULL` — use the configured default (`auto` unless overridden).

Do not backfill values in SQL. Resolution knows the registries and can preserve a retired literal
without rewriting history; a migration should not.

Matches and all clock/state columns are untouched. A rollback is not added; fleet migrations are
forward-only.

### Store API

Replace UI-facing one-field methods with an atomic preference value:

```go
type AppearancePreference struct {
	Chrome string
	Board  string
	Size   string
}

func (st *Store) Appearance(ctx context.Context, fingerprint string) (AppearancePreference, error)
func (st *Store) SetAppearance(ctx context.Context, fingerprint string, p AppearancePreference) error
```

`SetAppearance` updates all three columns in one statement. This prevents independent async writes
from producing an accidental mixed state. It validates fingerprint/account existence, not
registry membership; unknown literals remain writable for the same retirement-safe reason the
current `SetTheme` documents.

`Appearance` returns empty strings for nullable fields and `ErrNotFound` for a missing account.

Retain `Theme`/`SetTheme` only as short compatibility wrappers if another package still needs them
during the same PR. All production callers must move to the new API before the task ends, and the
wrappers should be marked deprecated for removal in redesign/07.

### Resolution policy

Resolve once per session in `internal/server`:

```go
type ResolvedAppearance struct {
	Appearance theme.Appearance
	Preference store.AppearancePreference
}
```

The effective values are chosen independently:

**Chrome**

1. Recognized non-empty stored `accounts.theme`.
2. Configured `CHESS_THEME`.

**Board**

1. Recognized non-empty stored `board_theme`.
2. If stored board is empty **and a recognized non-empty chrome choice was stored**, a board
   matching that resolved stored chrome name.
3. Configured `CHESS_BOARD_THEME` when it is a literal name.
4. A board matching resolved chrome when config is `match`.
5. `DefaultBoard()`.

Step 2 deliberately precedes config only for an account with a recognized legacy chrome choice:
an old Parchment user must remain Parchment/Parchment after deployment even if an operator later
changes the new board default. For a fresh account with no stored chrome choice, config drives
both defaults.

**Size**

1. Recognized non-empty stored `board_size`.
2. Configured `CHESS_BOARD_SIZE`.
3. `SizeAuto`.

Unknown stored values are logged at debug level and fall through without failing the session.
They are not automatically overwritten. A later user choice replaces them through
`SetAppearance`.

### Session and model state

`tui.Session` carries `theme.Appearance`, not a monolithic theme. `Game` keeps one current
appearance value and the literal preference being edited.

Every render uses the current in-memory appearance. A change in the future Profile UI must:

1. Update the selected field in memory.
2. Re-render the complete current screen immediately.
3. Queue persistence of the complete preference.
4. Report a save failure non-modally and keep the preview.

Persistence commands must be serialized or coalesced so rapid cycling cannot let an older async
write finish last. The Bubble Tea save coordinator is implemented with the Profile controls in
redesign/04; this task supplies the atomic store operation and test seam it needs.

Do not reconnect or reconstruct the match to apply appearance.

### Existing users and defaults

Required examples:

- Stored `theme=parchment`, new columns NULL → Parchment chrome, Parchment board, configured/auto
  size.
- Stored `theme=parchment`, `board_theme=ivory`, `board_size=large` → Parchment/Ivory/Large.
- Stored retired chrome, valid Ivory board → configured chrome, Ivory board.
- Valid Brutalist chrome, Ivory board → ASCII-safe whole frame, retained board preference Ivory.
- No account store → configured chrome/board/size.
- New account under defaults → Ivory/Ivory/Auto.

### Tests

Migration tests open a v1 database containing an account, active match and finished match, then
open it with the new store. Assert:

- Schema version advances by one.
- Account handle/theme and both matches are unchanged.
- New fields read empty.
- Applying a preference and reopening returns all three values.

Resolution tests table-drive every fallback case above and unknown literals. Theme tests sweep
all 25 chrome×board combinations at compact geometry and ensure no panic. Brutalist chrome across
all five boards must meet the existing plain-text contract.

Config tests reject unknown chrome, board and size values with complete valid-name messages.

## Acceptance criteria

- [ ] Chrome and board themes are separate registries with all five current names and independent
      lookup/default APIs.
- [ ] Every pure `Render*` receives one composed `Appearance`; no renderer reaches for process
      config or store state.
- [ ] Parchment chrome plus Ivory board visibly combines Parchment application chrome with Ivory
      board cells in both the gallery seam and live model.
- [ ] Brutalist chrome forces ASCII/no-colour output for every board choice without overwriting the
      selected board name.
- [ ] Migration v2 adds only nullable `board_theme` and `board_size`; all v1 account and match data
      survives byte-for-byte where applicable.
- [ ] Existing stored theme choices resolve to the same chrome and matching board on first
      post-migration connection.
- [ ] `SetAppearance` writes chrome, board and size atomically and allows unknown literal names.
- [ ] Unknown stored values fall back independently; one bad field does not discard two valid
      fields or prevent login.
- [ ] `CHESS_THEME`, `CHESS_BOARD_THEME` and `CHESS_BOARD_SIZE` validate at boot and list valid
      values on error.
- [ ] Fresh defaults resolve to Ivory chrome, Ivory board and Auto size.
- [ ] Existing screens remain navigable and the compact board remains playable throughout this
      transitional task.
- [ ] Theme/view purity, one-column glyph, zero-value render and existing match-flow tests pass.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- Appearance cards and async save coalescing in the Profile tab — redesign/04.
- Expanded gallery matrices and setting previews — redesign/03.
- Making Standard/Large geometry visible — redesign/06.
- User-defined colours, theme editing or font detection.
- Persisting board flip, keybindings or any gameplay preference.
- Changing match storage or the move-list-is-save contract.
