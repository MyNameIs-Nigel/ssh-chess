# Phase 2 · 05 — Single-Player Flow & TUI

**Phase:** 2 · **Depends on:** phase1/02, phase1/04, phase2/02, phase2/03, phase2/04 ·
**Blocks:** phase3/02 · **Parallel-safe with:** phase2/03, phase2/06

> **Phase 2.5 precedence:** Preserve the single root model, subscriber-driver loop, event re-arm,
> snapshot replacement, derived clocks, match creation/resume and actor-authoritative behavior.
> Redesign/04–06 supersede the title/lobby/setup/result/theme presentation. A deliberate `esc`
> returns to Play/Resume; Phase 3 reconnect to a live human match still lands directly on its
> board. See [`../redesign/README.md`](../redesign/README.md).

## Goal

Wire it all together into a game a person can sit down and play: title → lobby → pick a bot and a
time control → play → see the result → play again.

The whole of this task is the *human's* driver loop. Its shape is fixed by
`01-multiplayer-first-architecture.md` § Rule 1 — it is the same loop `bot.Drive` runs, and it must
stay that way, because Phase 3 makes a second copy of this model the opponent.

The one thing that must be visible and must not work: `MULTIPLAYER`, locked.

## References

| File | What to take |
| --- | --- |
| `01-multiplayer-first-architecture.md` | **Normative.** Rules 1, 2 and 4, and the compliance checklist |
| `../ssh-farm/internal/tui/game.go` | The single-root-model pattern, screen and overlay enums, the tick chain, and `waitKick` — **which must be adapted to re-arm**, unlike the original |
| `../ssh-moonminer/internal/tui/game.go` | `Init`/`Update`/`View` structure, `tea.View` usage, the v2 message names (`tea.KeyPressMsg`, `tea.MouseClickMsg`) |
| `../ssh-moonminer/internal/tui/overlay.go` | `compositeView` — faint the base, splice the overlay with `ansi.Cut` |
| `internal/tui/view/` (phase1/02) | The structs this task fills |
| `internal/tui/input/` (phase1/04) | The state machine and notation parser this task drives |
| `internal/tui/theme/` (phase1/02) | `theme.All()`, `theme.ByName`, `theme.Default()` — what the picker cycles and how an unresolvable stored name falls back |
| `internal/store/` (phase2/04) | `Store.SetTheme` / `Store.Theme` — the persistence side of the picker |

## Deliverables

- `internal/tui/` — `game.go` (root model), `screens.go`, `overlay.go`, `events.go`,
  `assemble.go` (snapshot → view structs), `mouse.go`
- `internal/server/server.go` — extend `attachSession` to resolve the handle, the player's stored
  theme preference, and look up a resumable match
- `internal/app/app.go` — construct the manager, the pool and the store; register shutdown hooks
- Tests — `game_test.go`, `flow_test.go`, `assemble_test.go`

## Spec

### One model, screens as an enum

Follow both siblings: a single `*Game` model, no child `tea.Model`s. Screens and overlays are
`int` enums and behaviour is method dispatch.

```go
type screen int
const (scrTitle screen = iota; scrLobby; scrSetup; scrBoard; scrResult; scrArchive; scrProfile)

type overlay int
const (ovNone overlay = iota; ovHelp; ovResignConfirm; ovDrawOffer; ovPromotion; ovLocked; ovError)
```

### The driver loop — Rule 2 in practice

```go
func (g *Game) Init() tea.Cmd {
	return tea.Batch(g.waitEvent(), tickCmd(g.tickInterval()))
}

func (g *Game) waitEvent() tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-g.sub.Events()
		if !ok {
			return matchClosedMsg{}
		}
		return matchEventMsg{ev}
	}
}

// in Update:
case matchEventMsg:
	g.apply(msg.ev)
	return g, g.waitEvent()   // ← RE-ARM. Omit this and you get exactly one opponent move.
```

`apply` must treat `EventSync` as a **replacement** — throw away the local view entirely and take
the snapshot. Never merge it.

`Submit` stays synchronous, called straight from `Update`, exactly as ssh-farm calls
`sess.Plant(...)`. The submitter wants to know immediately whether the move was legal, and the
actor's handlers are microseconds.

### The tick is a renderer and nothing else

```go
func (g *Game) tickInterval() time.Duration {
	if g.lowClock() { // either clock under 60s and the match is live
		return 100 * time.Millisecond
	}
	return time.Second
}
```

The tick redraws clock digits from the snapshot's derived values plus elapsed wall time. It
**mutates no state, advances no clock, and never decides a game is over.** Deleting the tick must
change nothing except that the digits stop animating — that is the test.

Idle disconnect is enforced inside the model on the tick (as both siblings do) because a 1 Hz
render keeps the transport busy and a connection-level idle timer would never fire. Do not
idle-kick a player whose match is live and whose clock is running — they are in a game; kick them
only from menu screens.

### Flow

**Title** → any key → **Lobby**.

**Lobby** shows the handle, the mode list, a resume card when `match.Manager.ActiveFor` returns
one, and (from Phase 3) watchable games.

```
  ┌◇ GAMBIT ─────────────────────────────────────────────┐
  │  IRON BISHOP #7fq3                                    │
  │                                                       │
  │  ▸ RESUME          vs ROOK · 3+2 · move 14 · 02:11    │
  │    PLAY A BOT      Six strengths, five time controls  │
  │    MULTIPLAYER 🔒  Arrives in beta                     │
  │    ARCHIVE         12 games                           │
  │    PROFILE                                            │
  └─ ↑↓ SELECT · ENTER · ? HELP · Q QUIT ─────────────────┘
```

The resume card must be the loudest thing on the screen when present. A player who wandered off
mid-game has a clock running; burying that would be a genuine harm, not a cosmetic one.

Selecting `MULTIPLAYER` opens `ovLocked`, which explains what it will be and dismisses on any key.
It must not be silently unselectable — a menu item that ignores you reads as a bug. Phase 3 deletes
the overlay and the `Locked` flag; nothing else on this screen changes.

**Setup** picks a level (1–6, with the descriptions from `phase2/03`), a time control (from
`data/timecontrols.toml`), and a colour (`WHITE`, `BLACK`, `RANDOM`). Then:

```go
id, err := g.matches.Create(ctx, match.Spec{White: ..., Black: ..., TimeControl: tc}, nowMs)
sub, err := g.matches.Join(ctx, id, g.fingerprint)
go bot.Drive(botCtx, botSub, chosenBot, botSeat, log)
```

Note what this is not: there is no "single-player mode" in the actor. A bot game is a match with a
`bot.Drive` goroutine attached to one seat.

**Board** — `phase1/04` owns the drawing and the input state machine. This task connects them:
input produces a `sim.Move`, the model calls `Submit`, the actor's `EventMove` comes back and
updates the view. **The model never applies a move to its own board.** Optimistic local
application is how a client and server end up disagreeing about a position; the round trip is
sub-millisecond in-process.

Board keys beyond `phase1/04`'s: `r` resign (via `ovResignConfirm`), `d` offer draw, `f` flip the
board, `?` help, `esc` back to lobby (the match keeps running, and the lobby shows the resume
card).

**Result** — headline, final position, reason, record, and `REMATCH` / `ARCHIVE` / `LOBBY`.
Rematch creates a fresh match with the colours swapped.

### Assembling views

`assemble.go` turns a `match.Snapshot` into a `view.BoardView`. It is pure and separately tested —
that is where the flip logic, the capture tray, the move-list pagination and the status string get
decided, and testing it needs no Bubble Tea program.

Use the snapshot's derived `WhiteMs`/`BlackMs` plus elapsed wall time since `AsOfMs` for the
running digit. Never recompute from `sim.Clock` against a local `time.Now()`.

### Overlays

Port `../ssh-moonminer/internal/tui/overlay.go`: faint the base, centre the panel, splice with
`ansi.Cut`. `ovPromotion` is driven by `phase1/04`'s `ModePromoting`.

### Theme selection

Resolve the session's theme once, in `attachSession`, in this order: the account's stored
`store.Theme` (`phase2/04`) if it names a theme `theme.ByName` still recognises, else
`cfg.Theme` (`CHESS_THEME`, `ivory` by default). This is the same "unset or unknown falls back to
config" rule `phase1/01` already uses for boot-time validation, applied per-player instead of
per-process.

The picker itself lives on the **profile** screen — a `THEME` row, cycling `theme.All()` in
display order on `←`/`→` or `enter`. Two things happen on a change, both from the same keypress:

```go
g.theme = newTheme                 // re-render everything from here on, this session
g.store.SetTheme(ctx, g.fingerprint, newTheme.Name)  // persist for next session
```

The re-render must be immediate — every screen after the profile page uses `g.theme`, so changing
it and then leaving the profile screen is the confirmation, not a separate "apply" step. The store
write is fire-and-forget from the model's perspective (log on error, do not block input on it);
losing a just-picked theme to a write failure is a poor experience, but blocking keystrokes on a
database round trip for a cosmetic preference is worse.

## Acceptance criteria

- [ ] A full game is playable end to end against every level at every time control, reaching a
      terminal result, driven in tests by calling `Update` directly with synthetic messages —
      never by starting a Bubble Tea program, matching how both siblings test.
- [ ] **The re-arm test:** a scripted opponent makes 10 consecutive moves and the model reflects
      all 10. (Without the re-arm this passes at 1 and fails at 2 — make the failure explicit in a
      comment so nobody "simplifies" it back.)
- [ ] `EventSync` mid-game replaces the model's view wholesale; a test injects a sync carrying a
      different position and asserts the model shows that position, not a merge.
- [ ] Deleting the tick handler changes no assertion in `flow_test.go` except clock-digit ones —
      enforced by a test that runs a whole game with the tick suppressed.
- [ ] A clock under 60 s raises the tick to 100 ms; above it, back to 1 s.
- [ ] The model never mutates its board directly: `grep -n 'sim.Apply' internal/tui` returns
      nothing.
- [ ] Resign requires confirmation; the draw offer overlay appears for the opponent and is cleared
      by the next move.
- [ ] Selecting `MULTIPLAYER` opens `ovLocked` and dismisses on any key. `MenuItem.Locked` is set
      from a single constant so Phase 3's unlock is a one-line diff.
- [ ] `esc` from a live board returns to the lobby with the match still running and the resume
      card showing the correct move number and clock.
- [ ] Reconnecting after a disconnect lands on the board with the correct position and a clock
      that reflects the time that passed.
- [ ] An idle player on a **menu** screen is disconnected at `CHESS_IDLE_TIMEOUT`; an idle player
      in a **live match** is not (their clock handles it).
- [ ] `assemble_test.go` covers flip, capture tray, move-list pagination and every status string
      with no Bubble Tea involved.
- [ ] Changing the theme on the profile screen re-renders every screen visited afterward in the new
      theme within the same session, with no reconnect required.
- [ ] Changing the theme calls `store.SetTheme`; a second `attachSession` for the same fingerprint
      (a fresh test session, not a reconnect of the live one) resolves the stored theme, not
      `cfg.Theme`.
- [ ] A fingerprint with no stored theme, and one whose stored name `theme.ByName` no longer
      recognises, both resolve to `cfg.Theme`.
- [ ] `go test -race ./internal/tui/...` passes.

## Out of scope / handoffs

- Matchmaking, challenge codes and unlocking the menu item — `phase3/01`, `phase3/02`.
- Spectator UI — `phase3/03`.
- The archive list and PGN pane — `phase3/04`. Phase 2 renders `ARCHIVE` as a stub that says so.
