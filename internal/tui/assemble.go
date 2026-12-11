package tui

import (
	"fmt"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Turning a match.Snapshot into a view.BoardView.
//
// Everything here is a pure function of its arguments, which is the point:
// flip, the capture tray, the move list and the status line are where the
// fiddly decisions live, and they are all testable without a Bubble Tea
// program anywhere in sight.

// offerState is where a draw offer stands, from the player's seat.
type offerState uint8

const (
	offerNone     offerState = iota
	offerIncoming            // the opponent has offered; the player may answer
	offerOutgoing            // the player has offered and is waiting
)

// boardOpts is everything the assembler needs that is not in the snapshot.
type boardOpts struct {
	Seat        match.Seat // which side the player is on
	Flipped     bool
	Cursor      int
	Selected    int
	LegalTo     []int
	YouLabel    string
	ThemLabel   string
	TimeControl string
	Version     string
	Offer       offerState
	NowMs       int64
	// Thinking marks the opponent as an engine that is working, which reads
	// differently from a human who has wandered off.
	Thinking bool
	// ThemDetail is the line under the opponent's name when it is an engine, "bot ·
	// level 3 · normal". Empty is a person, whose line says which side they play.
	ThemDetail string
	// Typing and Buffer are a move being typed as notation; Err is the last
	// thing the player tried that was refused, in their words.
	Typing bool
	Buffer string
	Err    string
	// Hints is the footer, built by the model because it knows which keys do
	// something right now.
	Hints []component.KeyHint
}

// assembleBoard builds the board screen's view model.
func assembleBoard(snap match.Snapshot, o boardOpts) view.BoardView {
	v := view.NewBoardView()
	v.Flipped = o.Flipped
	v.ToMove = view.Color(snap.ToMove)
	v.Cursor = o.Cursor
	v.Selected = o.Selected
	v.LegalTo = o.LegalTo
	v.TimeControl = o.TimeControl
	v.Version = o.Version
	v.Hints = o.Hints
	v.Spectators = snap.Spectators

	for sq := 0; sq < 64; sq++ {
		v.Board[sq] = view.Square{Piece: viewPiece(snap.Position.At(sq))}
	}

	if n := len(snap.Moves); n > 0 {
		last := snap.Moves[n-1]
		v.LastFrom, v.LastTo = last.From, last.To
	}
	if sim.InCheck(snap.Position) {
		v.CheckAt = snap.Position.KingSquare(snap.Position.ToMove)
	}

	v.Moves = movePairs(snap.SAN)

	white := view.PlayerCard{
		ClockMs:   clockFor(snap, sim.White, o.NowMs),
		Untimed:   snap.Clock.Untimed,
		Active:    !snap.Over() && snap.ToMove == sim.White,
		Connected: snap.Presence[match.SeatWhite],
		Captured:  capturedBy(snap.Position, sim.White),
	}
	black := view.PlayerCard{
		ClockMs:   clockFor(snap, sim.Black, o.NowMs),
		Untimed:   snap.Clock.Untimed,
		Active:    !snap.Over() && snap.ToMove == sim.Black,
		Connected: snap.Presence[match.SeatBlack],
		Captured:  capturedBy(snap.Position, sim.Black),
	}
	you, them := "you · "+seatWord(o.Seat), "opponent · "+seatWord(1-o.Seat)
	if o.ThemDetail != "" {
		them = o.ThemDetail
	}
	if o.Seat == match.SeatWhite {
		white.Handle, black.Handle = o.YouLabel, o.ThemLabel
		white.Role, black.Role = you, them
	} else {
		white.Handle, black.Handle = o.ThemLabel, o.YouLabel
		white.Role, black.Role = them, you
	}
	v.White, v.Black = white, black

	v.Status = statusLine(snap, o.Seat, o.Thinking)
	v.StatusTone = statusTone(snap, o.Seat)
	v.Detail = detailLine(snap, o)
	if o.Offer != offerNone && !snap.Over() {
		v.Status, v.StatusTone = "DRAW OFFERED", view.ToneWarn
	}
	return v
}

// seatWord names a seat for the line under a player's handle.
func seatWord(s match.Seat) string {
	if s == match.SeatBlack {
		return "black"
	}
	return "white"
}

// statusTone is how loudly the status line speaks: a win in green, a loss or
// check on the player's own move in red, the player's own move in brass, and
// everything that is only waiting kept quiet.
func statusTone(snap match.Snapshot, seat match.Seat) view.Tone {
	if snap.Over() {
		switch snap.Result {
		case sim.WhiteWins, sim.BlackWins:
			if (snap.Result == sim.WhiteWins) == (seat == match.SeatWhite) {
				return view.ToneGood
			}
			return view.ToneDanger
		}
		return view.ToneNeutral
	}
	switch yourTurn := snap.ToMove == seat.Color(); {
	case yourTurn && sim.InCheck(snap.Position):
		return view.ToneDanger
	case yourTurn:
		return view.ToneAccent
	}
	return view.ToneNeutral
}

// detailLine is the plain sentence beside the status chip: the most useful
// single thing to know right now. Anything that needs the player's attention
// outranks what is under the cursor.
func detailLine(snap match.Snapshot, o boardOpts) string {
	switch {
	case snap.Over():
		return resultDetail(snap)
	case o.Err != "":
		return capitalise(o.Err)
	case o.Typing:
		return "Typing a move: " + o.Buffer + "_ · enter plays it, esc cancels"
	case o.Offer == offerIncoming:
		return "Your opponent offers a draw · y accepts, n declines"
	case o.Offer == offerOutgoing:
		return "Draw offered · waiting for your opponent to answer"
	case o.Selected >= 0:
		return selectionDetail(snap.Position, o.Selected)
	}
	return ""
}

// selectionDetail describes the picked-up piece and what it can do: "Knight f3
// selected · 4 moves, 1 capture". It counts destinations, not moves, so the
// four promotion choices of one pawn move are one move; and a capture is any
// destination that takes a man (the engine flags en passant as one too).
func selectionDetail(pos sim.Position, from int) string {
	pc := pos.At(from)
	if pc.IsEmpty() {
		return ""
	}
	dests := map[int]bool{} // destination -> is a capture
	for _, mv := range sim.LegalMoves(pos) {
		if mv.From == from {
			dests[mv.To] = dests[mv.To] || mv.IsCapture()
		}
	}
	captures := 0
	for _, c := range dests {
		if c {
			captures++
		}
	}
	name := view.PieceType(pc.Type).Name()
	if len(dests) == 0 {
		return fmt.Sprintf("%s %s selected · no legal moves", name, sim.SquareName(from))
	}
	text := fmt.Sprintf("%s %s selected · %d %s", name, sim.SquareName(from), len(dests), plural(len(dests), "move", "moves"))
	if captures > 0 {
		text += fmt.Sprintf(", %d %s", captures, plural(captures, "capture", "captures"))
	}
	return text
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// capitalise upper-cases the first letter, for a lower-case error message
// that is about to start a sentence.
func capitalise(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

// clockFor is what a side's clock should read right now.
//
// The snapshot's WhiteMs/BlackMs are already derived by the actor as of
// AsOfMs; all that is added here is the wall time since. Recomputing from
// sim.Clock against a local clock instead would disagree with the server by
// the round trip, which is exactly the class of bug that makes a clock feel
// untrustworthy — so this is the only arithmetic the display does, and it only
// ever runs the digits down between frames.
func clockFor(snap match.Snapshot, c sim.Color, nowMs int64) int64 {
	remaining := snap.RemainingFor(c)
	if snap.Clock.Untimed || snap.Over() || snap.ToMove != c {
		return remaining
	}
	elapsed := nowMs - snap.AsOfMs
	if elapsed <= 0 {
		return remaining
	}
	if remaining <= elapsed {
		return 0
	}
	return remaining - elapsed
}

// statusLine is the sentence under the board.
func statusLine(snap match.Snapshot, seat match.Seat, thinking bool) string {
	if snap.Over() {
		return resultHeadline(snap, seat)
	}
	yourTurn := snap.ToMove == seat.Color()
	inCheck := sim.InCheck(snap.Position)
	switch {
	case yourTurn && inCheck:
		return "CHECK — YOUR MOVE"
	case yourTurn:
		return "YOUR MOVE"
	case inCheck:
		return "CHECK"
	case thinking:
		return "THINKING…"
	case !snap.Presence[1-seat]:
		return "OPPONENT DISCONNECTED"
	}
	return "WAITING FOR OPPONENT"
}

// resultHeadline says who won and why, from the reader's point of view. A
// player wants to know whether *they* won before they want to know the tag.
func resultHeadline(snap match.Snapshot, seat match.Seat) string {
	reason := terminationText(snap.Termination)
	switch snap.Result {
	case sim.Draw:
		return "DRAW — " + reason
	case sim.WhiteWins, sim.BlackWins:
		won := (snap.Result == sim.WhiteWins) == (seat == match.SeatWhite)
		if won {
			return "YOU WIN — " + reason
		}
		return "YOU LOSE — " + reason
	}
	return "GAME OVER"
}

// terminationText spells a termination for a player rather than for a database.
func terminationText(t sim.Termination) string {
	switch t {
	case sim.Checkmate:
		return "CHECKMATE"
	case sim.Stalemate:
		return "STALEMATE"
	case sim.Timeout:
		return "ON TIME"
	case sim.Resignation:
		return "BY RESIGNATION"
	case sim.Agreement:
		return "BY AGREEMENT"
	case sim.ThreefoldRepetition:
		return "BY REPETITION"
	case sim.FiftyMove:
		return "BY THE FIFTY-MOVE RULE"
	case sim.InsufficientMaterial:
		return "INSUFFICIENT MATERIAL"
	case sim.TimeoutVsInsufficientMaterial:
		return "TIME OUT VS INSUFFICIENT MATERIAL"
	case sim.Abandoned:
		return "ABANDONED"
	}
	return "GAME OVER"
}

// movePairs turns a flat SAN list into numbered rows.
//
// A game that ends on White's move leaves the Black column empty rather than
// dropping the row, which is what makes the last move visible on the result
// screen.
func movePairs(san []string) []view.MovePair {
	pairs := make([]view.MovePair, 0, (len(san)+1)/2)
	for i := 0; i < len(san); i += 2 {
		pair := view.MovePair{Number: i/2 + 1, White: san[i]}
		if i+1 < len(san) {
			pair.Black = san[i+1]
		}
		pairs = append(pairs, pair)
	}
	return pairs
}

// startingCount is how many of each piece a side begins with. Only the men
// that can be captured are here; a king cannot be.
var startingCount = map[sim.PieceType]int{
	sim.Queen:  1,
	sim.Rook:   2,
	sim.Bishop: 2,
	sim.Knight: 2,
	sim.Pawn:   8,
}

// trayOrder is the order captured men are shown in: most valuable first.
var trayOrder = []sim.PieceType{sim.Queen, sim.Rook, sim.Bishop, sim.Knight, sim.Pawn}

// capturedBy is the tray shown on `by`'s card: the opponent's men that are no
// longer on the board.
//
// It is derived from what is missing rather than from the move list, which
// makes it a pure function of the position and correct after any replay. The
// one thing it cannot see is promotion: a promoted pawn shows as a captured
// pawn and an uncaptured extra queen cancels out one that was taken. That is a
// rare and small lie on a decorative element, and the alternative — walking
// the move list on every frame — is not worth it.
func capturedBy(p sim.Position, by sim.Color) []view.Piece {
	victim := by.Opposite()
	remaining := map[sim.PieceType]int{}
	for sq := 0; sq < 64; sq++ {
		pc := p.At(sq)
		if !pc.IsEmpty() && pc.Color == victim {
			remaining[pc.Type]++
		}
	}
	var out []view.Piece
	for _, t := range trayOrder {
		for n := startingCount[t] - remaining[t]; n > 0; n-- {
			out = append(out, view.NewPiece(view.PieceType(t), view.Color(victim)))
		}
	}
	return out
}

func viewPiece(p sim.Piece) view.Piece {
	if p.IsEmpty() {
		return view.Empty
	}
	return view.NewPiece(view.PieceType(p.Type), view.Color(p.Color))
}

// resumeCard is the Play page's "you have a game running" card: who it is
// against, how it stands, the player's own clock and the position seen from
// their side.
func resumeCard(snap match.Snapshot, seat match.Seat, opponent, detail, timeControl string, nowMs int64) view.ResumeCard {
	card := view.ResumeCard{
		Opponent:    opponent,
		Detail:      detail,
		TimeControl: strings.ToLower(timeControl),
		Move:        snap.Position.FullMove,
		Colour:      seatWord(seat),
		ClockMs:     clockFor(snap, seat.Color(), nowMs),
		Untimed:     snap.Clock.Untimed,
		YourMove:    snap.ToMove == seat.Color(),
		Flipped:     seat == match.SeatBlack,
	}
	for sq := range card.Board {
		card.Board[sq] = viewPiece(snap.Position.At(sq))
	}
	return card
}

// resultDetail is the second line of the result screen: how the game ended and
// on which move.
func resultDetail(snap match.Snapshot) string {
	moves := (len(snap.Moves) + 1) / 2
	if moves == 0 {
		return fmt.Sprintf("%s · %s", snap.Result, terminationText(snap.Termination))
	}
	return fmt.Sprintf("%s · %s on move %d", snap.Result, terminationText(snap.Termination), moves)
}

// resultOpts is what the result assembler needs besides the snapshot.
type resultOpts struct {
	Seat match.Seat
	// Board is the final position as assembleBoard built it.
	Board view.BoardView
	// Opponent is the fact as listed ("Bishop · level 3") and OpponentName the
	// word the sentences use ("Bishop resigned.").
	Opponent, OpponentName string
	TimeControl            string
	NowMs                  int64
	Record                 view.RecordLine
}

// assembleResult builds the game-over screen's view model, less the actions and
// keys, which are the model's. Every word on it is read off the finished game:
// how it ended, who won, the last move, the move count and the clocks.
func assembleResult(snap match.Snapshot, o resultOpts) view.ResultView {
	you, them := o.Seat.Color(), o.Seat.Color().Opposite()
	return view.ResultView{
		Board:       o.Board,
		Outcome:     resultOutcome(snap, o.Seat),
		Headline:    resultWord(snap.Termination),
		Verdict:     resultVerdict(snap, o.Seat),
		Detail:      resultNote(snap, o.Seat, o.OpponentName),
		Opponent:    o.Opponent,
		TimeControl: o.TimeControl,
		YourMs:      clockFor(snap, you, o.NowMs),
		TheirMs:     clockFor(snap, them, o.NowMs),
		Untimed:     snap.Clock.Untimed,
		Record:      o.Record,
		// An abandoned game counts for nothing and is not among the player's games.
		Saved: snap.Termination != sim.Abandoned,
	}
}

// resultOutcome is how the game ended for the player, which colours the headline.
func resultOutcome(snap match.Snapshot, seat match.Seat) view.Outcome {
	switch snap.Result {
	case sim.WhiteWins, sim.BlackWins:
		if (snap.Result == sim.WhiteWins) == (seat == match.SeatWhite) {
			return view.OutcomeWin
		}
		return view.OutcomeLoss
	}
	return view.OutcomeDraw
}

// resultWord is the word a game's ending is headlined with. A draw that has no
// word of its own is a DRAW, and the quiet line under the verdict says which.
func resultWord(t sim.Termination) string {
	switch t {
	case sim.Checkmate:
		return "CHECKMATE"
	case sim.Stalemate:
		return "STALEMATE"
	case sim.Resignation:
		return "RESIGNED"
	case sim.Timeout:
		return "TIME"
	case sim.ThreefoldRepetition:
		return "REPETITION"
	case sim.Abandoned:
		return "ABANDONED"
	case sim.Agreement, sim.FiftyMove, sim.InsufficientMaterial, sim.TimeoutVsInsufficientMaterial:
		return "DRAW"
	}
	return "GAME OVER"
}

// resultVerdict is the bold sentence: "You win with white in 31 moves." A game
// with no moves has no length to give.
func resultVerdict(snap match.Snapshot, seat match.Seat) string {
	side := seatWord(seat)
	var s string
	switch resultOutcome(snap, seat) {
	case view.OutcomeWin:
		s = "You win with " + side
	case view.OutcomeLoss:
		s = "You lose with " + side
	default:
		s = "Drawn with " + side
		if snap.Result == sim.ResultOngoing {
			s = "No result with " + side
		}
	}
	if n := (len(snap.Moves) + 1) / 2; n > 0 {
		s += fmt.Sprintf(" in %d %s", n, plural(n, "move", "moves"))
	}
	return s + "."
}

// resultNote is the quiet line on how the game ended. It says only what the game
// holds: the mating move, whose clock fell, who resigned.
func resultNote(snap match.Snapshot, seat match.Seat, opponent string) string {
	lost := snap.Result != sim.Draw && resultOutcome(snap, seat) == view.OutcomeLoss
	who := func(you, them string) string {
		if lost {
			return you
		}
		return them
	}
	if opponent == "" {
		opponent = "Opponent"
	}
	switch snap.Termination {
	case sim.Checkmate:
		if n := len(snap.SAN); n > 0 && strings.HasSuffix(snap.SAN[n-1], "#") {
			return snap.SAN[n-1] + " was checkmate."
		}
		return "The king had no escape."
	case sim.Stalemate:
		return "No legal move, and no check."
	case sim.Resignation:
		return who("You resigned.", opponent+" resigned.")
	case sim.Timeout:
		return who("Your clock ran out.", opponent+"'s clock ran out.")
	case sim.Agreement:
		return "Both sides agreed to a draw."
	case sim.ThreefoldRepetition:
		return "The same position came up three times."
	case sim.FiftyMove:
		return "No capture or pawn move in 50 moves."
	case sim.InsufficientMaterial:
		return "Neither side has the pieces to mate."
	case sim.TimeoutVsInsufficientMaterial:
		return "Time ran out; mate was impossible."
	case sim.Abandoned:
		return "The game was abandoned."
	}
	return ""
}

// capitalWord is a word with only its first letter in capitals: "BISHOP" is
// "Bishop".
func capitalWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}
