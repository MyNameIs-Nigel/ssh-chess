package tui

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/bot"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Starting, resuming and leaving a match.
//
// There is no "single-player mode" anywhere in here. A bot game is an ordinary
// match with a bot.Drive goroutine attached to one seat, created through the
// same Manager.Create every human game will use in phase 3
// (docs/01-multiplayer-first-architecture.md, Rule 1).

// startMatchCmd creates a match against the chosen level and attaches both
// seats.
//
// It runs off the update goroutine because it writes to SQLite, and returns
// its outcome as a message — the same shape ssh-farm uses for anything that
// can block.
func (g *Game) startMatchCmd() tea.Cmd {
	var (
		level      = g.setupLevel()
		tc         = g.setupTimeControl()
		human      = g.seatFor(g.setup.Colour)
		mgr        = g.deps.Matches
		fp         = g.sess.Identity.Fingerprint
		nowMs      = g.nowMs()
		humanSeat  = match.SeatFor(human)
		engineSeat = match.SeatFor(human.Opposite())
	)
	if mgr == nil {
		return func() tea.Msg { return errMsg{errors.New("no match manager")} }
	}

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()

		spec := match.Spec{
			TimeControl: sim.TimeControl{
				ID:          tc.ID,
				InitialMs:   tc.InitialMs,
				IncrementMs: tc.IncrementMs,
				Untimed:     tc.Untimed,
			},
			// Bot games stay off the watch list. Phase 3's watch screen is
			// for games between people; a gallery for someone playing the
			// computer is noise, and nobody asked to be watched.
			Private: true,
		}
		person := match.Occupant{Fingerprint: fp}
		engine := match.Occupant{Engine: &match.EngineSpec{Level: level.ID}}
		if humanSeat == match.SeatWhite {
			spec.White, spec.Black = person, engine
		} else {
			spec.White, spec.Black = engine, person
		}

		id, err := mgr.Create(ctx, spec, nowMs)
		if err != nil {
			return matchStartedMsg{err: fmt.Errorf("could not start the game: %w", err)}
		}
		sub, err := mgr.Join(ctx, id, fp)
		if err != nil {
			return matchStartedMsg{err: fmt.Errorf("could not take your seat: %w", err)}
		}
		engineSub, err := mgr.Seat(ctx, id, engineSeat)
		if err != nil {
			return matchStartedMsg{err: fmt.Errorf("could not seat your opponent: %w", err)}
		}
		return matchStartedMsg{
			id: id, sub: sub, seat: humanSeat,
			engineSub: engineSub, engineSeat: engineSeat,
			level: level, tcID: tc.ID, tcLabel: tc.Label, showBoard: true,
		}
	}
}

// resumeCmd rejoins an unfinished match and restarts its opponent.
//
// Restarting the driver is the part that is easy to forget: the actor survived
// the disconnect and the clock kept running, but the goroutine that was
// answering for the bot did not, so without this the player would come back to
// a game nobody is playing against them.
func (g *Game) resumeCmd(id string) tea.Cmd {
	mgr, st, c := g.deps.Matches, g.deps.Store, g.deps.Content
	fp := g.sess.Identity.Fingerprint
	if mgr == nil || st == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()

		row, err := st.LoadMatch(ctx, id)
		if err != nil {
			return matchStartedMsg{err: fmt.Errorf("could not read your game: %w", err)}
		}
		sub, err := mgr.Join(ctx, id, fp)
		if err != nil {
			return matchStartedMsg{err: fmt.Errorf("could not rejoin your game: %w", err)}
		}

		humanSeat := match.SeatWhite
		engineSeat := match.SeatBlack
		engineLevel := row.BlackBot
		if row.BlackFP == fp {
			humanSeat, engineSeat = match.SeatBlack, match.SeatWhite
			engineLevel = row.WhiteBot
		}

		msg := matchStartedMsg{id: id, sub: sub, seat: humanSeat, resumed: true, tcID: row.TimeControl}
		if tc, ok := c.TimeControl(row.TimeControl); ok {
			msg.tcLabel = tc.Label
		} else {
			msg.tcLabel = row.TimeControl
		}
		if engineLevel > 0 {
			level, ok := levelFor(c, engineLevel)
			if !ok {
				return matchStartedMsg{err: fmt.Errorf("this game's opponent (level %d) no longer exists", engineLevel)}
			}
			engineSub, err := mgr.Seat(ctx, id, engineSeat)
			if err != nil {
				return matchStartedMsg{err: fmt.Errorf("could not restart your opponent: %w", err)}
			}
			msg.engineSub, msg.engineSeat, msg.level = engineSub, engineSeat, level
		}
		return msg
	}
}

// matchStarted installs a freshly created or resumed match.
func (g *Game) matchStarted(m matchStartedMsg) tea.Cmd {
	// Starting only ever gates a fresh creation (beginStart/rematch), never a
	// resume, but clearing it unconditionally here is harmless either way —
	// the doc's step 5, "On error, clear Starting, remain on setup, restore
	// Start focus and show a Problem dialog."
	g.setup.Starting = false
	if m.err != nil {
		g.showError(m.err)
		return nil
	}

	// Whatever this session was attached to (the finished game a rematch comes
	// from) is let go now that its replacement exists, and not before: a start
	// that fails leaves the screen it came from with its game intact.
	g.leaveMatch()

	g.matchID = m.id
	g.sub = m.sub
	g.seat = m.seat
	g.flipped = m.seat == match.SeatBlack
	g.tcLabel = m.tcLabel
	g.matchLevelID, g.matchTCID = m.level.ID, m.tcID
	g.haveSnap = false
	g.input = input.New(homeCursor(m.seat))
	g.opponent, g.opponentDetail = "OPPONENT", ""
	g.thinking = false

	cmds := []tea.Cmd{g.waitEvent()}
	if m.level.ID != 0 {
		g.opponent = m.level.Display()
		g.opponentDetail = fmt.Sprintf("bot · level %d · %s", m.level.ID, strings.ToLower(m.level.Name))
	}
	if m.engineSub != nil {
		g.thinking = true
		cmds = append(cmds, g.startDriver(m))
	}
	if m.showBoard {
		g.screen = scrBoard
	} else {
		// A resume lands on Play rather than the board. haveSnap is still
		// false here — the first EventSync has not arrived yet — so the
		// Resume control cannot be focused until replace() sees it; see
		// awaitingResumeFocus there for the "do not steal focus from a
		// player who already moved" half of docs/redesign/04's rule.
		g.awaitingResumeFocus = true
	}
	return tea.Batch(cmds...)
}

// startDriver spawns the opponent.
//
// The seed comes from the match id, so a given game is reproducible while
// different games differ — which is what makes a bug in a bot's play
// something you can go back and watch again.
func (g *Game) startDriver(m matchStartedMsg) tea.Cmd {
	g.stopDriver()
	ctx, cancel := context.WithCancel(context.Background())
	g.botCancel = cancel
	g.engineSub = m.engineSub

	opponent := bot.New(m.level, seedFor(m.id), g.deps.Log)
	sub, seat, log := m.engineSub, m.engineSeat, g.deps.Log
	go func() {
		if err := bot.Drive(ctx, sub, opponent, seat, log); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("opponent stopped", "match", m.id, "error", err)
		}
	}()
	return nil
}

// stopDriver ends the opponent goroutine. Safe to call when there is none.
func (g *Game) stopDriver() {
	if g.botCancel != nil {
		g.botCancel()
		g.botCancel = nil
	}
	g.thinking = false
}

// leaveMatch detaches from a match this session is finished with. It does not
// end the match — nothing here can, and a match with no subscribers keeps
// running until it has a result.
func (g *Game) leaveMatch() {
	g.stopDriver()
	if g.engineSub != nil {
		g.engineSub.Close()
		g.engineSub = nil
	}
	if g.sub != nil {
		g.sub.Close()
		g.sub = nil
	}
	g.matchID = ""
	g.haveSnap = false
	g.snap = match.Snapshot{}
}

// resumeCardNow derives the lobby's resume card from the live snapshot, or nil
// when there is no unfinished game to advertise.
//
// Derived on every render rather than cached, for the same reason the board's
// clocks are: a stored card freezes its own digits. The version of this that
// cached a *view.ResumeCard had two bugs at once — the clock stopped as soon
// as the player reached the lobby, and a reconnecting player got no card at
// all, because the only thing that ever rebuilt it was pressing `esc` off the
// board. A player who reconnects has never been on the board this session, so
// there was no way back into their own game.
func (g *Game) resumeCardNow() *view.ResumeCard {
	if !g.haveSnap || g.snap.Over() {
		return nil
	}
	card := resumeCard(g.snap, g.seat, g.opponent, g.opponentDetail, g.tcLabel, g.nowMs())
	return &card
}

// recordResult folds a finished game into the session's win/loss/draw tally,
// so the result screen and the lobby agree without another database read.
func (g *Game) recordResult(snap match.Snapshot) {
	switch snap.Result {
	case sim.Draw:
		g.record.Draws++
	case sim.WhiteWins:
		if g.seat == match.SeatWhite {
			g.record.Wins++
		} else {
			g.record.Losses++
		}
	case sim.BlackWins:
		if g.seat == match.SeatBlack {
			g.record.Wins++
		} else {
			g.record.Losses++
		}
	}
}

// homeCursor is where the cursor starts: in front of the player's own pieces.
func homeCursor(seat match.Seat) int {
	if seat == match.SeatBlack {
		return 52 // e7
	}
	return 12 // e2
}

// seedFor derives a stable seed from a match id.
func seedFor(id string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	return h.Sum64()
}

// levelFor is content.BotLevel lookup with a usable fallback, for a level id
// read back out of the database.
func levelFor(c *content.Content, id int) (content.BotLevel, bool) {
	if c == nil {
		return content.BotLevel{}, false
	}
	if id >= 4 && id <= 6 && id > len(c.BotLevels) {
		id = 3 // Resume retired or disabled levels at Normal.
	}
	return c.BotLevel(id)
}
