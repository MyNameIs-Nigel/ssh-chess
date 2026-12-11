package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
)

// The model's own messages.
//
// matchEventMsg and matchClosedMsg both carry the subscriber they came from.
// A player who leaves one match and starts another has two waitEvent commands
// briefly in flight, and without the tag the old one's last gasp would be
// applied to the new game.
type (
	matchEventMsg struct {
		sub *match.Subscriber
		ev  match.Event
	}
	matchClosedMsg struct {
		sub *match.Subscriber
	}
	// tickMsg is the render heartbeat. It carries the time so the model never
	// has to ask for it twice in one frame.
	tickMsg time.Time
	// matchStartedMsg reports the outcome of creating or resuming a match,
	// which happens off the update goroutine because it touches SQLite.
	matchStartedMsg struct {
		id   string
		sub  *match.Subscriber
		seat match.Seat

		// engineSub is the opponent's attachment, when the opponent is one of
		// ours. Nil for a match against a person.
		engineSub  *match.Subscriber
		engineSeat match.Seat
		level      content.BotLevel

		// tcID is the time control's stable id, which a rematch repeats.
		tcID    string
		tcLabel string
		// showBoard sends the player straight to the board; a resume lands
		// them on the lobby with a card instead, because they may have come
		// back for something else.
		showBoard bool
		resumed   bool

		err error
	}
	// errMsg surfaces a background failure as an overlay.
	errMsg struct{ err error }
)

// waitEvent is the push side of Rule 2, and the single most important five
// lines in the model.
//
// It reads exactly one event and returns it as a message. Update must then
// call it again — see the re-arm in Update's matchEventMsg case. ssh-farm's
// waitKick deliberately does *not* re-arm, because a kick happens at most
// once; copying that here gives you exactly one opponent move and then
// silence, which is the most commonly made mistake when porting the pattern.
//
// The subscriber is captured in the closure rather than read from the model,
// because this function body runs on a different goroutine from Update.
func (g *Game) waitEvent() tea.Cmd {
	sub := g.sub
	if sub == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-sub.Events()
		if !ok {
			return matchClosedMsg{sub: sub}
		}
		return matchEventMsg{sub: sub, ev: ev}
	}
}

// tickCmd schedules the next render heartbeat.
func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// tickInterval is how often the clock digits redraw.
//
// Faster when a clock is low, because the difference between 0:03 and 0:02 is
// the whole game at that point and a one-second granularity makes the last
// seconds feel like they are lying.
func (g *Game) tickInterval() time.Duration {
	if g.lowClock() {
		return 100 * time.Millisecond
	}
	return time.Second
}

// lowClock reports whether either side is inside the last minute of a live
// game.
func (g *Game) lowClock() bool {
	if !g.haveSnap || g.snap.Over() || g.snap.Clock.Untimed {
		return false
	}
	const lowMs = 60_000
	return g.snap.WhiteMs < lowMs || g.snap.BlackMs < lowMs
}

// apply folds one event into the model.
//
// Every branch that carries a snapshot *replaces* the model's copy. EventSync
// in particular is never merged: it exists precisely because the actor decided
// this subscriber's view could not be trusted, and applying it as an increment
// would keep whatever was wrong about it (see
// docs/01-multiplayer-first-architecture.md, Rule 3).
func (g *Game) apply(ev match.Event) {
	switch typed := ev.(type) {
	case match.EventSync:
		g.replace(typed.Snap)
	case match.EventMove:
		g.replace(typed.Snap)
	case match.EventResult:
		g.replace(typed.Snap)
		g.recordResult(typed.Snap)
		g.finish()
	case match.EventClock:
		// A derived reading from the actor. It updates the digits and nothing
		// else — no position, no result, no decision.
		if g.haveSnap {
			g.snap.WhiteMs, g.snap.BlackMs = typed.WhiteMs, typed.BlackMs
			g.snap.AsOfMs = g.nowMs()
		}
	case match.EventOffer:
		g.applyOffer(typed)
	case match.EventPresence:
		if g.haveSnap {
			g.snap.Presence[typed.Seat] = typed.Connected
		}
	}
}

// replace takes a snapshot wholesale.
func (g *Game) replace(snap match.Snapshot) {
	g.snap = snap
	g.haveSnap = true
	// The input state machine holds a cursor and possibly a piece picked up on
	// the old position. The cursor is still meaningful; a selection may not
	// be, so it is dropped whenever the position moves under it.
	if g.input.Selected >= 0 && snap.ToMove != g.seat.Color() {
		g.input = input.New(g.input.Cursor)
	}

	// A resumed match's Resume control was not renderable until this first
	// snapshot arrived. Claim it now — but only if the player has not moved
	// focus since entry (docs/redesign/04: "An event must not steal focus
	// after the player started navigating").
	if g.awaitingResumeFocus {
		g.awaitingResumeFocus = false
		if !g.userMovedFocus && g.screen == scrDashboard && g.dash.Tab == tabPlay {
			g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.resume"}
		}
	}
}

// applyOffer keeps the model's mirror of the outstanding offer in sync with
// the actor's own, the same way EventClock's WhiteMs/BlackMs update the
// cached snapshot without waiting for the next full replace() — the doc's
// draw offer is an inline strip driven entirely by g.snap.Offer (see
// assembleBoard's status chip), not a dialog, so there is nothing else to
// raise or lower here.
func (g *Game) applyOffer(ev match.EventOffer) {
	if ev.Kind != match.OfferDraw || !g.haveSnap {
		return
	}
	if !ev.Active {
		g.snap.Offer = nil
		return
	}
	g.snap.Offer = &match.OfferState{Kind: ev.Kind, From: ev.From}
}

// finish moves to the result screen once the match has a result — but only
// if the player is actually looking at the board. A player watching the
// clock tick down from the dashboard is not yanked onto a result screen out
// from under them; Resume simply disappears from Play (resumeAvailable
// already excludes a finished snap.Over() match) and dashboard focus
// reconciles onto whatever is now nearest, which is "surfacing the result
// without leaving a dead action" without a special-cased banner
// (docs/redesign/04, "Play page").
func (g *Game) finish() {
	g.stopDriver()
	if g.screen == scrBoard {
		g.screen = scrResult
		g.initResult()
	} else if g.screen == scrDashboard {
		g.reconcileDashboardFocus()
	}
	// An asynchronous result may make Resign or Promotion obsolete mid-dialog
	// (the doc's "an asynchronous match event may close an obsolete dialog...
	// and must reconcile focus safely"); Help, Locked, Problem, Disconnect and
	// a chooser are unaffected by a board result and stay open.
	if g.dialog.Kind == dialogResign || g.dialog.Kind == dialogPromotion {
		g.closeDialog()
	}
}
