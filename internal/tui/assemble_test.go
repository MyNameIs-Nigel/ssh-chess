package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// The assembler is a pile of pure functions, and this file tests them as such:
// no store, no manager, no subscriber, no Bubble Tea. Every snapshot here is a
// struct literal or a replay, built in the test and passed straight in.
//
// That is worth defending rather than merely observing — see
// TestTheAssemblerImportsNoBubbleTea at the bottom.

// snapOf replays a line and packages it as the actor would have.
func snapOf(t *testing.T, uciList string, tc sim.TimeControl, nowMs int64) match.Snapshot {
	t.Helper()
	g, err := sim.ReplayAt(sim.StartPosition(), uciList, tc, nowMs)
	if err != nil {
		t.Fatalf("replay %q: %v", uciList, err)
	}
	whiteMs, blackMs := sim.Remaining(g.Clock, g.Position.ToMove, nowMs)
	return match.Snapshot{
		ID:       "test-match",
		Position: g.Position,
		Moves:    g.Moves,
		SAN:      sim.SANList(g),
		Clock:    g.Clock,
		ToMove:   g.Position.ToMove,
		WhiteMs:  whiteMs,
		BlackMs:  blackMs,
		Presence: [2]bool{true, true},
		AsOfMs:   nowMs,
	}
}

func untimed() sim.TimeControl {
	return sim.TimeControl{ID: "untimed", Untimed: true}
}

func blitz() sim.TimeControl {
	return sim.TimeControl{ID: "blitz-3-2", InitialMs: 180_000, IncrementMs: 2_000}
}

// ---- flip -------------------------------------------------------------

// TestFlipIsCarriedNotApplied is the important one. Flipping is the renderer's
// job: view.BoardView.Board is always in absolute square order, a1 at index 0,
// and the renderer reads it backwards when Flipped is set. An assembler that
// "helpfully" reversed the array here would be flipped twice on screen for a
// black player and not at all for a white one.
func TestFlipIsCarriedNotApplied(t *testing.T) {
	snap := snapOf(t, "", untimed(), baseMs)

	upright := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, NowMs: baseMs})
	flipped := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, Flipped: true, NowMs: baseMs})

	if upright.Flipped {
		t.Error("a white seat produced a flipped view")
	}
	if !flipped.Flipped {
		t.Error("Flipped was not carried through to the view")
	}
	if upright.Board != flipped.Board {
		t.Error("the board array changed with the flip — flipping belongs to the renderer, " +
			"and doing it here means it happens twice")
	}
	// a1 is index 0 in both, and it holds a white rook in the start position.
	for name, v := range map[string]view.BoardView{"upright": upright, "flipped": flipped} {
		got := v.Board[0].Piece
		want := view.NewPiece(view.PieceType(sim.Rook), view.Color(sim.White))
		if got != want {
			t.Errorf("%s: Board[0] (a1) = %v, want the white rook", name, got)
		}
	}
}

// TestPlayerCardsFollowTheSeatNotTheFlip: White's card is White's card whichever
// way up the board is drawn. The panel decides which one sits at the top from
// BoardView.Flipped; if the labels were swapped here too they would cancel out.
func TestPlayerCardsFollowTheSeatNotTheFlip(t *testing.T) {
	snap := snapOf(t, "", untimed(), baseMs)

	asWhite := assembleBoard(snap, boardOpts{
		Seat: match.SeatWhite, YouLabel: "YOU", ThemLabel: "THEM", NowMs: baseMs,
	})
	if asWhite.White.Handle != "YOU" || asWhite.Black.Handle != "THEM" {
		t.Errorf("white seat: white=%q black=%q, want YOU/THEM", asWhite.White.Handle, asWhite.Black.Handle)
	}

	asBlack := assembleBoard(snap, boardOpts{
		Seat: match.SeatBlack, Flipped: true, YouLabel: "YOU", ThemLabel: "THEM", NowMs: baseMs,
	})
	if asBlack.White.Handle != "THEM" || asBlack.Black.Handle != "YOU" {
		t.Errorf("black seat: white=%q black=%q, want THEM/YOU", asBlack.White.Handle, asBlack.Black.Handle)
	}
}

// TestOnlyTheSideToMoveIsActive drives the card highlight, and it must go quiet
// the moment the game ends — an "active" card on a finished game reads as a
// clock still running.
func TestOnlyTheSideToMoveIsActive(t *testing.T) {
	snap := snapOf(t, "e2e4", untimed(), baseMs)
	v := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, NowMs: baseMs})
	if v.White.Active {
		t.Error("white is active with black to move")
	}
	if !v.Black.Active {
		t.Error("black is not active with black to move")
	}

	snap.Result, snap.Termination = sim.WhiteWins, sim.Resignation
	over := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, NowMs: baseMs})
	if over.White.Active || over.Black.Active {
		t.Error("a card is still active after the game ended")
	}
}

// ---- the capture tray -------------------------------------------------

func TestTrayIsEmptyAtTheStart(t *testing.T) {
	v := assembleBoard(snapOf(t, "", untimed(), baseMs), boardOpts{Seat: match.SeatWhite, NowMs: baseMs})
	if len(v.White.Captured) != 0 || len(v.Black.Captured) != 0 {
		t.Errorf("captures before a move was played: white=%v black=%v", v.White.Captured, v.Black.Captured)
	}
}

// TestTrayShowsTheVictimsMenOnTheCaptorsCard pins both halves of the
// convention: the tray hangs on the card of whoever did the taking, and the men
// in it are drawn in the *loser's* colour.
func TestTrayShowsTheVictimsMenOnTheCaptorsCard(t *testing.T) {
	// 1. e4 d5 2. exd5 — White is a black pawn up.
	snap := snapOf(t, "e2e4 d7d5 e4d5", untimed(), baseMs)
	v := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, NowMs: baseMs})

	if len(v.Black.Captured) != 0 {
		t.Errorf("black's tray = %v, want empty — black has taken nothing", v.Black.Captured)
	}
	want := []view.Piece{view.NewPiece(view.PieceType(sim.Pawn), view.Color(sim.Black))}
	if len(v.White.Captured) != 1 || v.White.Captured[0] != want[0] {
		t.Errorf("white's tray = %v, want one black pawn", v.White.Captured)
	}
}

// TestTrayIsOrderedMostValuableFirst — a tray that reordered itself as men
// arrived would flicker between frames.
func TestTrayIsOrderedMostValuableFirst(t *testing.T) {
	// Black is missing a queen, a rook, a bishop, a knight and two pawns;
	// White's men are all present, so only White's tray fills.
	p, err := sim.ParseFEN("1n2kb2/5ppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQ - 0 20")
	if err != nil {
		t.Fatal(err)
	}
	snap := match.Snapshot{Position: p, ToMove: p.ToMove, Clock: sim.NewClock(untimed(), baseMs), AsOfMs: baseMs}

	got := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, NowMs: baseMs}).White.Captured

	want := []sim.PieceType{sim.Queen, sim.Rook, sim.Rook, sim.Bishop, sim.Knight, sim.Pawn, sim.Pawn, sim.Pawn, sim.Pawn, sim.Pawn}
	if len(got) != len(want) {
		t.Fatalf("tray has %d men (%v), want %d", len(got), got, len(want))
	}
	for i, w := range want {
		expect := view.NewPiece(view.PieceType(w), view.Color(sim.Black))
		if got[i] != expect {
			t.Errorf("tray[%d] = %v, want %v — the tray is not most-valuable-first", i, got[i], expect)
		}
	}
}

// TestTrayCountsPromotionAsTheAssemblerDocuments locks in the known lie rather
// than pretending it is not there. capturedBy diffs the board against the
// starting army, so a promoted pawn reads as a captured pawn and the new queen
// masks a real one. The comment on capturedBy explains why that trade is taken;
// this test means nobody can change the behaviour by accident.
func TestTrayCountsPromotionAsTheAssemblerDocuments(t *testing.T) {
	// White has promoted a pawn: 8 pawns became 7 pawns + a second queen, with
	// nothing captured by anybody.
	p, err := sim.ParseFEN("4k3/8/8/8/8/8/PPPPPPP1/RNBQKBNRQ w - - 0 1")
	if err == nil {
		t.Fatalf("that FEN has nine men on the back rank and should not parse: %s", sim.FEN(p))
	}

	p, err = sim.ParseFEN("Q3k3/8/8/8/8/8/PPPPPPP1/RNBQKBNR b KQ - 0 30")
	if err != nil {
		t.Fatal(err)
	}
	snap := match.Snapshot{Position: p, ToMove: p.ToMove, Clock: sim.NewClock(untimed(), baseMs), AsOfMs: baseMs}

	tray := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, NowMs: baseMs}).Black.Captured
	if len(tray) != 1 || tray[0] != view.NewPiece(view.PieceType(sim.Pawn), view.Color(sim.White)) {
		t.Fatalf("black's tray = %v, want the documented single white pawn from the promotion", tray)
	}
	// And the extra queen is *not* reported as an extra: the count is clamped
	// by the loop, not allowed to go negative.
	for _, pc := range tray {
		if pc == view.NewPiece(view.PieceType(sim.Queen), view.Color(sim.White)) {
			t.Error("a promotion produced a phantom captured queen")
		}
	}
}

// ---- the move list ----------------------------------------------------

func TestMovePairsNumbersAndPairsPlies(t *testing.T) {
	for _, tc := range []struct {
		name string
		san  []string
		want []view.MovePair
	}{
		{"empty", nil, []view.MovePair{}},
		{"one ply", []string{"e4"}, []view.MovePair{{Number: 1, White: "e4"}}},
		{"one move", []string{"e4", "e5"}, []view.MovePair{{Number: 1, White: "e4", Black: "e5"}}},
		{
			"ends on white",
			[]string{"e4", "e5", "Nf3"},
			[]view.MovePair{{Number: 1, White: "e4", Black: "e5"}, {Number: 2, White: "Nf3"}},
		},
		{
			"ends on black",
			[]string{"e4", "e5", "Nf3", "Nc6"},
			[]view.MovePair{{Number: 1, White: "e4", Black: "e5"}, {Number: 2, White: "Nf3", Black: "Nc6"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := movePairs(tc.san)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d rows %v, want %d", len(got), got, len(tc.want))
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("row %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestAGameEndingOnWhitesMoveKeepsItsLastRow is the reason the odd case is not
// simply dropped: the mating move is White's, and the result screen has to show
// it.
func TestAGameEndingOnWhitesMoveKeepsItsLastRow(t *testing.T) {
	// Scholar's mate: 7 plies, mate delivered by White.
	snap := snapOf(t, "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7", untimed(), baseMs)
	pairs := movePairs(snap.SAN)

	if len(pairs) != 4 {
		t.Fatalf("%d rows for 7 plies, want 4", len(pairs))
	}
	last := pairs[3]
	if last.Number != 4 || last.White == "" {
		t.Fatalf("last row = %+v, want move 4 with White's mate", last)
	}
	if last.Black != "" {
		t.Errorf("last row invented a black reply: %q", last.Black)
	}
	if !strings.HasSuffix(last.White, "#") {
		t.Errorf("last row = %q, want the mating move with its # suffix", last.White)
	}
}

// TestTheMoveListGrowsByOneRowEveryTwoPlies walks a whole game and checks the
// pairing never drifts. Pagination itself (which rows are on screen, and the
// "N earlier" line) is the renderer's, and view's own tests cover it — what
// must hold here is that row N always carries plies 2N-2 and 2N-1.
func TestTheMoveListGrowsByOneRowEveryTwoPlies(t *testing.T) {
	line := strings.Fields("e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 e1g1 f8e7 d2d3 e8g8 c1g5 d7d6 b1c3 c8g4")
	for n := 0; n <= len(line); n++ {
		snap := snapOf(t, strings.Join(line[:n], " "), untimed(), baseMs)
		pairs := movePairs(snap.SAN)

		if want := (n + 1) / 2; len(pairs) != want {
			t.Fatalf("%d plies produced %d rows, want %d", n, len(pairs), want)
		}
		for i, p := range pairs {
			if p.Number != i+1 {
				t.Fatalf("%d plies: row %d is numbered %d", n, i, p.Number)
			}
			if p.White != snap.SAN[2*i] {
				t.Fatalf("%d plies: row %d white = %q, want %q", n, i, p.White, snap.SAN[2*i])
			}
			if 2*i+1 < len(snap.SAN) && p.Black != snap.SAN[2*i+1] {
				t.Fatalf("%d plies: row %d black = %q, want %q", n, i, p.Black, snap.SAN[2*i+1])
			}
		}
	}
}

// ---- status strings ---------------------------------------------------

// TestEveryStatusLine covers all seven branches of statusLine. They are the
// player's only prose feedback on a live board, so each one is pinned.
func TestEveryStatusLine(t *testing.T) {
	// Black to move, no check: 1. e4.
	quiet := snapOf(t, "e2e4", untimed(), baseMs)
	// Black to move and in check: 1. e4 f5 2. Qh5+.
	check := snapOf(t, "e2e4 f7f5 d1h5", untimed(), baseMs)

	for _, tc := range []struct {
		name     string
		snap     match.Snapshot
		seat     match.Seat
		thinking bool
		presence [2]bool
		want     string
	}{
		{"your move", quiet, match.SeatBlack, false, [2]bool{true, true}, "YOUR MOVE"},
		{"your move in check", check, match.SeatBlack, false, [2]bool{true, true}, "CHECK — YOUR MOVE"},
		{"their move in check", check, match.SeatWhite, false, [2]bool{true, true}, "CHECK"},
		{"engine thinking", quiet, match.SeatWhite, true, [2]bool{true, true}, "THINKING…"},
		{"opponent gone", quiet, match.SeatWhite, false, [2]bool{true, false}, "OPPONENT DISCONNECTED"},
		{"waiting", quiet, match.SeatWhite, false, [2]bool{true, true}, "WAITING FOR OPPONENT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := tc.snap
			snap.Presence = tc.presence
			if got := statusLine(snap, tc.seat, tc.thinking); got != tc.want {
				t.Errorf("statusLine = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCheckBeatsThinking: the two can be true at once, and a player in check
// needs to be told so before they are told the engine is busy.
func TestCheckBeatsThinking(t *testing.T) {
	check := snapOf(t, "e2e4 f7f5 d1h5", untimed(), baseMs)
	if got := statusLine(check, match.SeatWhite, true); got != "CHECK" {
		t.Errorf("statusLine = %q, want CHECK to win over THINKING…", got)
	}
}

// TestAFinishedGameNeverShowsALiveStatus — whatever else is true of the
// snapshot, "YOUR MOVE" on a finished game is a bug.
func TestAFinishedGameNeverShowsALiveStatus(t *testing.T) {
	snap := snapOf(t, "e2e4", untimed(), baseMs)
	snap.Result, snap.Termination = sim.BlackWins, sim.Resignation
	snap.Presence = [2]bool{true, false}

	for _, seat := range []match.Seat{match.SeatWhite, match.SeatBlack} {
		got := statusLine(snap, seat, true)
		if strings.Contains(got, "MOVE") || got == "THINKING…" || got == "OPPONENT DISCONNECTED" {
			t.Errorf("seat %v: finished game shows %q", seat, got)
		}
	}
}

// TestResultHeadlineIsFromTheReadersPointOfView: the same finished game reads
// differently on each player's screen, and getting this backwards is the single
// most insulting bug the result screen can have.
func TestResultHeadlineIsFromTheReadersPointOfView(t *testing.T) {
	for _, tc := range []struct {
		result       sim.Result
		white, black string
	}{
		{sim.WhiteWins, "YOU WIN — CHECKMATE", "YOU LOSE — CHECKMATE"},
		{sim.BlackWins, "YOU LOSE — CHECKMATE", "YOU WIN — CHECKMATE"},
		{sim.Draw, "DRAW — CHECKMATE", "DRAW — CHECKMATE"},
	} {
		snap := match.Snapshot{Result: tc.result, Termination: sim.Checkmate}
		if got := resultHeadline(snap, match.SeatWhite); got != tc.white {
			t.Errorf("%v white sees %q, want %q", tc.result, got, tc.white)
		}
		if got := resultHeadline(snap, match.SeatBlack); got != tc.black {
			t.Errorf("%v black sees %q, want %q", tc.result, got, tc.black)
		}
	}

	// An abandoned match has a termination but no result; it must not claim
	// anybody won.
	orphan := match.Snapshot{Result: sim.ResultOngoing, Termination: sim.Abandoned}
	if got := resultHeadline(orphan, match.SeatWhite); got != "GAME OVER" {
		t.Errorf("a result-less termination reads %q, want GAME OVER", got)
	}
}

// TestEveryTerminationHasPlayerFacingWords: no termination may fall through to
// the generic fallback, because that is how a real ending ships as "GAME OVER"
// and nobody notices for a month.
func TestEveryTerminationHasPlayerFacingWords(t *testing.T) {
	all := []sim.Termination{
		sim.Checkmate, sim.Stalemate, sim.Timeout, sim.Resignation, sim.Agreement,
		sim.ThreefoldRepetition, sim.FiftyMove, sim.InsufficientMaterial,
		sim.TimeoutVsInsufficientMaterial, sim.Abandoned,
	}
	seen := map[string]sim.Termination{}
	for _, term := range all {
		got := terminationText(term)
		if got == "" || got == "GAME OVER" {
			t.Errorf("termination %q renders as %q — it fell through to the fallback", term, got)
		}
		if got != strings.ToUpper(got) {
			t.Errorf("termination %q renders as %q, which is not in the screen's case", term, got)
		}
		if prev, dup := seen[got]; dup {
			t.Errorf("terminations %q and %q both render as %q", prev, term, got)
		}
		seen[got] = term
	}
	// The zero value is the one that is allowed to be generic.
	if got := terminationText(sim.TerminationNone); got != "GAME OVER" {
		t.Errorf("TerminationNone renders as %q, want the GAME OVER fallback", got)
	}
}

func TestResultDetailCountsFullMoves(t *testing.T) {
	// Scholar's mate: 7 plies is move 4.
	snap := snapOf(t, "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7", untimed(), baseMs)
	snap.Result, snap.Termination = sim.WhiteWins, sim.Checkmate
	if got, want := resultDetail(snap), "1-0 · CHECKMATE on move 4"; got != want {
		t.Errorf("resultDetail = %q, want %q", got, want)
	}

	// A game abandoned before a move was played has no move number to give.
	empty := match.Snapshot{Result: sim.ResultOngoing, Termination: sim.Abandoned}
	if got, want := resultDetail(empty), "* · ABANDONED"; got != want {
		t.Errorf("resultDetail = %q, want %q", got, want)
	}
}

// ---- clocks -----------------------------------------------------------

// TestClockOnlyRunsDownForTheSideToMove. The snapshot's figures are the actor's,
// derived as of AsOfMs; the display's single job is to keep the moving side's
// digits ticking between frames. Running both would show a player their own
// clock draining on the opponent's turn.
func TestClockOnlyRunsDownForTheSideToMove(t *testing.T) {
	snap := snapOf(t, "e2e4", blitz(), baseMs) // black to move
	const elapsed = 5_000

	if got, want := clockFor(snap, sim.White, baseMs+elapsed), snap.WhiteMs; got != want {
		t.Errorf("white's clock moved on black's turn: %d, want %d", got, want)
	}
	if got, want := clockFor(snap, sim.Black, baseMs+elapsed), snap.BlackMs-elapsed; got != want {
		t.Errorf("black's clock = %d, want %d", got, want)
	}
}

func TestClockDoesNotRunBackwardsOrBelowZero(t *testing.T) {
	snap := snapOf(t, "e2e4", blitz(), baseMs)

	// A frame stamped before AsOfMs (a clock that stepped backwards, or a
	// snapshot that arrived from the future) must not add time.
	if got, want := clockFor(snap, sim.Black, baseMs-10_000), snap.BlackMs; got != want {
		t.Errorf("a backwards clock gave black %d, want %d", got, want)
	}
	// Past the flag it pins at zero rather than going negative.
	if got := clockFor(snap, sim.Black, baseMs+snap.BlackMs+1); got != 0 {
		t.Errorf("an expired clock reads %d, want 0", got)
	}
}

func TestUntimedAndFinishedClocksAreFrozen(t *testing.T) {
	un := snapOf(t, "e2e4", untimed(), baseMs)
	if got, want := clockFor(un, sim.Black, baseMs+60_000), un.BlackMs; got != want {
		t.Errorf("an untimed clock ran down to %d, wanted %d", got, want)
	}

	over := snapOf(t, "e2e4", blitz(), baseMs)
	over.Result, over.Termination = sim.WhiteWins, sim.Resignation
	if got, want := clockFor(over, sim.Black, baseMs+60_000), over.BlackMs; got != want {
		t.Errorf("a finished game's clock ran down to %d, wanted %d", got, want)
	}
}

// ---- the resume card --------------------------------------------------

// TestResumeCardShowsThePlayersOwnClock — the lobby card advertises the game
// back to one specific player, so it is their clock and their turn on it.
func TestResumeCardShowsThePlayersOwnClock(t *testing.T) {
	snap := snapOf(t, "e2e4", blitz(), baseMs) // black to move

	asBlack := resumeCard(snap, match.SeatBlack, "GAMBIT BOT", "bot · level 3", "3+2", baseMs+3_000)
	if !asBlack.YourMove {
		t.Error("black is to move but the card says otherwise")
	}
	if want := snap.BlackMs - 3_000; asBlack.ClockMs != want {
		t.Errorf("black's card shows %d, want %d", asBlack.ClockMs, want)
	}

	asWhite := resumeCard(snap, match.SeatWhite, "GAMBIT BOT", "bot · level 3", "3+2", baseMs+3_000)
	if asWhite.YourMove {
		t.Error("white is not to move but the card says they are")
	}
	if asWhite.ClockMs != snap.WhiteMs {
		t.Errorf("white's card ran their clock down on black's turn: %d, want %d", asWhite.ClockMs, snap.WhiteMs)
	}
	if asWhite.Move != snap.Position.FullMove {
		t.Errorf("card move = %d, want %d", asWhite.Move, snap.Position.FullMove)
	}
	if asWhite.Opponent != "GAMBIT BOT" || asWhite.TimeControl != "3+2" {
		t.Errorf("card = %+v, want the opponent and time control passed in", asWhite)
	}
}

// ---- board wiring -----------------------------------------------------

// TestCheckAndLastMoveAreMarked: both are highlights the renderer draws from
// sentinels, and NewBoardView's -1 defaults are what "nothing here" means.
func TestCheckAndLastMoveAreMarked(t *testing.T) {
	fresh := assembleBoard(snapOf(t, "", untimed(), baseMs), boardOpts{Seat: match.SeatWhite, NowMs: baseMs})
	if fresh.LastFrom != -1 || fresh.LastTo != -1 {
		t.Errorf("a game with no moves marks a last move: %d→%d", fresh.LastFrom, fresh.LastTo)
	}
	if fresh.CheckAt != -1 {
		t.Errorf("a quiet position marks a check at %d", fresh.CheckAt)
	}

	// 1. e4 f5 2. Qh5+ — black's king is in check and the queen just moved.
	snap := snapOf(t, "e2e4 f7f5 d1h5", untimed(), baseMs)
	v := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, NowMs: baseMs})
	if want := square(t, "d1"); v.LastFrom != want {
		t.Errorf("LastFrom = %s, want d1", sim.SquareName(v.LastFrom))
	}
	if want := square(t, "h5"); v.LastTo != want {
		t.Errorf("LastTo = %s, want h5", sim.SquareName(v.LastTo))
	}
	if want := square(t, "e8"); v.CheckAt != want {
		t.Errorf("CheckAt = %s, want the black king on e8", sim.SquareName(v.CheckAt))
	}
}

func square(t *testing.T, name string) int {
	t.Helper()
	sq, ok := sim.ParseSquareName(name)
	if !ok {
		t.Fatalf("%q is not a square", name)
	}
	return sq
}

// ---- the purity guard -------------------------------------------------

// TestTheAssemblerImportsNoBubbleTea enforces the seam by reading the file.
//
// assemble.go is the boundary between "a match happened" and "here is what it
// looks like": everything it does is a pure function of a snapshot, which is
// what lets this whole file test the fiddliest parts of the UI without a
// program, a terminal or a goroutine. A single tea import would end that, and
// it would end it quietly — the tests here would keep passing while becoming
// much harder to write. Cheaper to fail on the import.
func TestTheAssemblerImportsNoBubbleTea(t *testing.T) {
	// Parsed whole, not ImportsOnly: the second half of this test walks the
	// declarations, and ImportsOnly stops reading at the import block.
	file, err := parser.ParseFile(token.NewFileSet(), "assemble.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if strings.Contains(path, "bubbletea") || strings.Contains(path, "lipgloss") {
			t.Errorf("assemble.go imports %q — the assembler must stay a pure snapshot→view-model function", path)
		}
	}
	// And it should not have grown a package-level variable to remember things
	// between frames either.
	for _, decl := range file.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for _, name := range vs.Names {
					if name.Name != "startingCount" && name.Name != "trayOrder" {
						t.Errorf("assemble.go declares package-level var %q — the assembler is stateless", name.Name)
					}
				}
			}
		}
	}
}

// ---- the live board's prose ---------------------------------------------

func TestSelectionDetailCountsDestinationsAndCaptures(t *testing.T) {
	fen := func(s string) sim.Position { return sim.MustParseFEN(s) }
	at := func(name string) int {
		sq, ok := sim.ParseSquareName(name)
		if !ok {
			t.Fatalf("bad square %q", name)
		}
		return sq
	}
	for _, tc := range []struct {
		name string
		pos  sim.Position
		from string
		want string
	}{
		{"start knight", sim.StartPosition(), "g1", "Knight g1 selected · 2 moves"},
		{"one move is singular", fen("4k3/8/8/8/8/P7/8/4K3 w - - 0 1"), "a3", "Pawn a3 selected · 1 move"},
		{"a capture is counted", fen("4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1"), "e4", "Pawn e4 selected · 2 moves, 1 capture"},
		{"en passant is a capture", fen("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1"), "e5", "Pawn e5 selected · 2 moves, 1 capture"},
		{"promotions are one move per square", fen("1n2k3/P7/8/8/8/8/8/4K3 w - - 0 1"), "a7", "Pawn a7 selected · 2 moves, 1 capture"},
		{"nothing to do", sim.StartPosition(), "a1", "Rook a1 selected · no legal moves"},
		{"an empty square selects nothing", sim.StartPosition(), "e4", ""},
	} {
		if got := selectionDetail(tc.pos, at(tc.from)); got != tc.want {
			t.Errorf("%s: selectionDetail = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestStatusToneFollowsTheSituation(t *testing.T) {
	quiet := snapOf(t, "e2e4", untimed(), baseMs)
	check := snapOf(t, "e2e4 f7f5 d1h5", untimed(), baseMs)
	mate := snapOf(t, "f2f3 e7e5 g2g4 d8h4", untimed(), baseMs)
	mate.Result, mate.Termination = sim.BlackWins, sim.Checkmate
	draw := snapOf(t, "e2e4", untimed(), baseMs)
	draw.Result, draw.Termination = sim.Draw, sim.Agreement

	for _, tc := range []struct {
		name string
		snap match.Snapshot
		seat match.Seat
		want view.Tone
	}{
		{"your move", quiet, match.SeatBlack, view.ToneAccent},
		{"waiting", quiet, match.SeatWhite, view.ToneNeutral},
		{"in check on your move", check, match.SeatBlack, view.ToneDanger},
		{"their king in check", check, match.SeatWhite, view.ToneNeutral},
		{"a win", mate, match.SeatBlack, view.ToneGood},
		{"a loss", mate, match.SeatWhite, view.ToneDanger},
		{"a draw", draw, match.SeatWhite, view.ToneNeutral},
	} {
		if got := statusTone(tc.snap, tc.seat); got != tc.want {
			t.Errorf("%s: statusTone = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestTheDetailLineSaysTheMostUsefulThing: a refused action outranks typing,
// which outranks an offer, which outranks what is selected; and a finished
// game says how it ended.
func TestTheDetailLineSaysTheMostUsefulThing(t *testing.T) {
	snap := snapOf(t, "e2e4", untimed(), baseMs)
	g1, _ := sim.ParseSquareName("g8")
	all := boardOpts{Seat: match.SeatBlack, Selected: g1, Typing: true, Buffer: "Nf", Offer: offerIncoming, Err: "that move is not legal here"}

	for _, tc := range []struct {
		name   string
		mutate func(*boardOpts)
		want   string
	}{
		{"error first", func(o *boardOpts) {}, "That move is not legal here"},
		{"then typing", func(o *boardOpts) { o.Err = "" }, "Typing a move: Nf_ · enter plays it, esc cancels"},
		{"then an incoming offer", func(o *boardOpts) { o.Err, o.Typing = "", false }, "Your opponent offers a draw · y accepts, n declines"},
		{"then our own offer", func(o *boardOpts) { o.Err, o.Typing, o.Offer = "", false, offerOutgoing }, "Draw offered · waiting for your opponent to answer"},
		{"then the selection", func(o *boardOpts) { o.Err, o.Typing, o.Offer = "", false, offerNone }, "Knight g8 selected · 2 moves"},
		{"else nothing", func(o *boardOpts) { o.Err, o.Typing, o.Offer, o.Selected = "", false, offerNone, -1 }, ""},
	} {
		o := all
		tc.mutate(&o)
		if got := detailLine(snap, o); got != tc.want {
			t.Errorf("%s: detailLine = %q, want %q", tc.name, got, tc.want)
		}
	}

	over := snapOf(t, "e2e4", untimed(), baseMs)
	over.Result, over.Termination = sim.WhiteWins, sim.Resignation
	if got := detailLine(over, all); got != resultDetail(over) {
		t.Errorf("a finished game's detail = %q, want %q whatever else is set", got, resultDetail(over))
	}
}

func TestAssembleFillsTheStatusChipRolesAndVersion(t *testing.T) {
	snap := snapOf(t, "e2e4", untimed(), baseMs)

	v := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, YouLabel: "ME", ThemLabel: "BISHOP", ThemDetail: "bot · level 3 · normal",
		Selected: -1, Version: "1.2.3", NowMs: baseMs})
	if v.Black.Role != "you · black" || v.White.Role != "bot · level 3 · normal" {
		t.Errorf("roles = %q / %q, want you · black / bot · level 3 · normal", v.Black.Role, v.White.Role)
	}
	// A human opponent has no detail to give, so the line says which side they play.
	humanOpp := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, YouLabel: "ME", ThemLabel: "THEM", Selected: -1, NowMs: baseMs})
	if humanOpp.White.Role != "opponent · white" {
		t.Errorf("a human opponent's role = %q", humanOpp.White.Role)
	}
	if v.Status != "YOUR MOVE" || v.StatusTone != view.ToneAccent || v.Version != "1.2.3" {
		t.Errorf("status %q tone %v version %q", v.Status, v.StatusTone, v.Version)
	}

	human := assembleBoard(snap, boardOpts{Seat: match.SeatWhite, Selected: -1, NowMs: baseMs})
	if human.Black.Role != "opponent · black" || human.White.Role != "you · white" {
		t.Errorf("roles = %q / %q", human.White.Role, human.Black.Role)
	}

	// A draw offer takes the chip over, from either side, until the game ends.
	for _, offer := range []offerState{offerIncoming, offerOutgoing} {
		v := assembleBoard(snap, boardOpts{Seat: match.SeatBlack, Selected: -1, Offer: offer, NowMs: baseMs})
		if v.Status != "DRAW OFFERED" || v.StatusTone != view.ToneWarn {
			t.Errorf("offer %v: status %q tone %v, want a DRAW OFFERED warning", offer, v.Status, v.StatusTone)
		}
	}
	over := snap
	over.Result, over.Termination = sim.WhiteWins, sim.Resignation
	if v := assembleBoard(over, boardOpts{Seat: match.SeatBlack, Selected: -1, Offer: offerIncoming, NowMs: baseMs}); v.Status == "DRAW OFFERED" {
		t.Error("an offer outlived the game on the status chip")
	}
}

func TestBoardHintsFollowWhatTheKeysDoNow(t *testing.T) {
	keys := func(g *Game) string { return hintKeys(g.boardHints()) }
	labelOf := func(g *Game, key string) string {
		for _, h := range g.boardHints() {
			if h.Key == key {
				return h.Label
			}
		}
		return ""
	}

	g := &Game{input: input.New(28)}
	if got := labelOf(g, "enter"); got != "pick up" {
		t.Errorf("idle enter = %q, want pick up", got)
	}
	g.input.Selected = 28
	if got := labelOf(g, "enter"); got != "put down" {
		t.Errorf("enter with a piece in hand = %q, want put down", got)
	}
	// The keys that must survive a narrow footer come before the optional ones.
	if got := keys(g); !strings.HasPrefix(got, "←↑↓→ enter / esc ? ") {
		t.Errorf("hint order = %q", got)
	}

	g.input.Mode = input.ModeTyping
	if got := keys(g); got != "enter esc " {
		t.Errorf("typing hints = %q, want only enter and esc", got)
	}
}

// ---- the result screen ---------------------------------------------------

// resultSnap is a finished game of n full moves, the last of them lastSAN.
func resultSnap(res sim.Result, term sim.Termination, moves int, lastSAN string) match.Snapshot {
	snap := match.Snapshot{Result: res, Termination: term, Moves: make([]sim.Move, moves*2-1)}
	for i := 0; i < len(snap.Moves); i++ {
		snap.SAN = append(snap.SAN, "e4")
	}
	if lastSAN != "" && len(snap.SAN) > 0 {
		snap.SAN[len(snap.SAN)-1] = lastSAN
	}
	return snap
}

// TestResultWordsComeFromHowTheGameEnded: the headline is a word, not a sentence,
// and the verdict and the quiet line read right for whoever is looking.
func TestResultWordsComeFromHowTheGameEnded(t *testing.T) {
	for _, tc := range []struct {
		name                string
		snap                match.Snapshot
		seat                match.Seat
		word, verdict, note string
		outcome             view.Outcome
	}{
		{"mate won", resultSnap(sim.WhiteWins, sim.Checkmate, 31, "Re8#"), match.SeatWhite,
			"CHECKMATE", "You win with white in 31 moves.", "Re8# was checkmate.", view.OutcomeWin},
		{"mate lost", resultSnap(sim.WhiteWins, sim.Checkmate, 31, "Re8#"), match.SeatBlack,
			"CHECKMATE", "You lose with black in 31 moves.", "Re8# was checkmate.", view.OutcomeLoss},
		{"i resigned", resultSnap(sim.BlackWins, sim.Resignation, 17, ""), match.SeatWhite,
			"RESIGNED", "You lose with white in 17 moves.", "You resigned.", view.OutcomeLoss},
		{"they resigned", resultSnap(sim.WhiteWins, sim.Resignation, 17, ""), match.SeatWhite,
			"RESIGNED", "You win with white in 17 moves.", "Bishop resigned.", view.OutcomeWin},
		{"my flag fell", resultSnap(sim.BlackWins, sim.Timeout, 9, ""), match.SeatWhite,
			"TIME", "You lose with white in 9 moves.", "Your clock ran out.", view.OutcomeLoss},
		{"their flag fell", resultSnap(sim.WhiteWins, sim.Timeout, 1, ""), match.SeatWhite,
			"TIME", "You win with white in 1 move.", "Bishop's clock ran out.", view.OutcomeWin},
		{"stalemate", resultSnap(sim.Draw, sim.Stalemate, 40, ""), match.SeatBlack,
			"STALEMATE", "Drawn with black in 40 moves.", "No legal move, and no check.", view.OutcomeDraw},
		{"agreed", resultSnap(sim.Draw, sim.Agreement, 24, ""), match.SeatWhite,
			"DRAW", "Drawn with white in 24 moves.", "Both sides agreed to a draw.", view.OutcomeDraw},
		{"repetition", resultSnap(sim.Draw, sim.ThreefoldRepetition, 24, ""), match.SeatWhite,
			"REPETITION", "Drawn with white in 24 moves.", "The same position came up three times.", view.OutcomeDraw},
		{"fifty moves", resultSnap(sim.Draw, sim.FiftyMove, 80, ""), match.SeatWhite,
			"DRAW", "Drawn with white in 80 moves.", "No capture or pawn move in 50 moves.", view.OutcomeDraw},
		{"bare kings", resultSnap(sim.Draw, sim.InsufficientMaterial, 60, ""), match.SeatWhite,
			"DRAW", "Drawn with white in 60 moves.", "Neither side has the pieces to mate.", view.OutcomeDraw},
		{"flag and no mate", resultSnap(sim.Draw, sim.TimeoutVsInsufficientMaterial, 60, ""), match.SeatWhite,
			"DRAW", "Drawn with white in 60 moves.", "Time ran out; mate was impossible.", view.OutcomeDraw},
		{"abandoned", match.Snapshot{Result: sim.ResultOngoing, Termination: sim.Abandoned}, match.SeatWhite,
			"ABANDONED", "No result with white.", "The game was abandoned.", view.OutcomeDraw},
		{"mate without a mating move on record", resultSnap(sim.WhiteWins, sim.Checkmate, 3, "Qxf7"), match.SeatWhite,
			"CHECKMATE", "You win with white in 3 moves.", "The king had no escape.", view.OutcomeWin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resultWord(tc.snap.Termination); got != tc.word {
				t.Errorf("word = %q, want %q", got, tc.word)
			}
			if got := resultVerdict(tc.snap, tc.seat); got != tc.verdict {
				t.Errorf("verdict = %q, want %q", got, tc.verdict)
			}
			if got := resultNote(tc.snap, tc.seat, "Bishop"); got != tc.note {
				t.Errorf("note = %q, want %q", got, tc.note)
			}
			if got := resultOutcome(tc.snap, tc.seat); got != tc.outcome {
				t.Errorf("outcome = %v, want %v", got, tc.outcome)
			}
		})
	}
}

// TestEveryTerminationHasAHeadlineWordAndAQuietLine: no ending may fall through
// to the generic words, which is how a real ending ships as "GAME OVER".
func TestEveryTerminationHasAHeadlineWordAndAQuietLine(t *testing.T) {
	seen := map[string]sim.Termination{}
	for _, term := range []sim.Termination{
		sim.Checkmate, sim.Stalemate, sim.Timeout, sim.Resignation, sim.Agreement, sim.ThreefoldRepetition,
		sim.FiftyMove, sim.InsufficientMaterial, sim.TimeoutVsInsufficientMaterial, sim.Abandoned,
	} {
		word := resultWord(term)
		if word == "" || word == "GAME OVER" || word != strings.ToUpper(word) {
			t.Errorf("termination %q is headlined %q", term, word)
		}
		for _, r := range word {
			if r != ' ' && (r < 'A' || r > 'Z') {
				t.Errorf("%q has %q, which the display font cannot draw", word, r)
			}
		}
		if note := resultNote(match.Snapshot{Termination: term, Result: sim.Draw}, match.SeatWhite, "Bishop"); note == "" {
			t.Errorf("termination %q has no quiet line", term)
		}
		seen[word] = term
	}
	if resultWord(sim.TerminationNone) != "GAME OVER" {
		t.Error("the zero termination is the one allowed to be generic")
	}
}

// TestAssembleResultReadsTheClocksAndKeepsAnAbandonedGameOutOfTheSaved: the
// clocks are the snapshot's, frozen at the end; the saved note is for the games
// the store counts.
func TestAssembleResultReadsTheClocksAndKeepsAnAbandonedGameOutOfTheSaved(t *testing.T) {
	snap := resultSnap(sim.WhiteWins, sim.Checkmate, 31, "Re8#")
	snap.WhiteMs, snap.BlackMs = 42_600, 118_100
	snap.Clock = sim.Clock{}
	opts := resultOpts{Seat: match.SeatBlack, Opponent: "Bishop · level 3", OpponentName: "Bishop", TimeControl: "3+2 blitz", NowMs: baseMs + 60_000}
	v := assembleResult(snap, opts)
	if v.YourMs != 118_100 || v.TheirMs != 42_600 {
		t.Errorf("black sees clocks %d / %d, want their own 118100 first", v.YourMs, v.TheirMs)
	}
	if v.Untimed || !v.Saved || v.Opponent != "Bishop · level 3" || v.TimeControl != "3+2 blitz" {
		t.Errorf("view = %+v", v)
	}
	if got := assembleResult(match.Snapshot{Termination: sim.Abandoned}, opts); got.Saved {
		t.Error("an abandoned game counts for nothing and is not saved to the player's games")
	}
	snap.Clock = sim.Clock{Untimed: true}
	if !assembleResult(snap, opts).Untimed {
		t.Error("an untimed game has clocks to show")
	}
}

func TestCapitalWord(t *testing.T) {
	for in, want := range map[string]string{"BISHOP": "Bishop", "bishop": "Bishop", "": "", "q": "Q", "NEW KNIGHT": "New knight"} {
		if got := capitalWord(in); got != want {
			t.Errorf("capitalWord(%q) = %q, want %q", in, got, want)
		}
	}
}
