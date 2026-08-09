package input

import (
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Mode is where the player is in the act of making a move.
type Mode uint8

// The four input modes.
const (
	// ModeCursor is browsing: arrows move, enter picks up.
	ModeCursor Mode = iota
	// ModeHolding has a piece picked up: arrows move, enter drops, esc cancels.
	ModeHolding
	// ModeTyping has the notation buffer open.
	ModeTyping
	// ModePromoting is choosing what a pawn becomes.
	ModePromoting
)

// maxBuffer caps the notation buffer. The longest legal input is a
// fully-disambiguated promotion capture ("Qh4xe1=Q"), so this is generous.
const maxBuffer = 12

// State is the whole of the move-input state machine.
type State struct {
	Mode     Mode
	Cursor   int
	Selected int    // -1 when nothing is picked up
	Buffer   string // notation being typed
	Err      string // transient parse or legality message
	Pending  Move   // a promotion awaiting its piece
}

// New returns a state browsing at the given square.
func New(cursor int) State {
	return State{Mode: ModeCursor, Cursor: clampSquare(cursor), Selected: -1}
}

// KeyType is a normalised key press. internal/tui translates bubbletea's
// key messages into these, so this package stays free of the TUI framework
// and the whole state machine stays testable as a pure function.
type KeyType uint8

// The key kinds the state machine understands.
const (
	KeyRune KeyType = iota
	KeyEnter
	KeySpace
	KeyEsc
	KeyBackspace
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
)

// Key is one normalised key press.
type Key struct {
	Type KeyType
	Rune rune
}

// Rune builds a printable key press.
func RuneKey(r rune) Key { return Key{Type: KeyRune, Rune: r} }

// Handle advances the state machine by one key press.
//
// The third return is whether a move was submitted; when it is true the second
// is that move and the state has returned to browsing. Nothing here decides
// whether a move is *legal* — every branch consults src, and the match actor
// validates again on its own goroutine regardless (phase2/02).
func (s State) Handle(k Key, src LegalMoveSource, flipped bool) (State, Move, bool) {
	switch s.Mode {
	case ModeHolding:
		return s.handleHolding(k, src, flipped)
	case ModeTyping:
		return s.handleTyping(k, src)
	case ModePromoting:
		return s.handlePromoting(k, src)
	default:
		return s.handleCursor(k, src, flipped)
	}
}

// Click resolves a mouse click on a square.
//
// A click is exactly "move the cursor there, then press enter". Reusing the
// keyboard path is what stops mouse behaviour from drifting away from keyboard
// behaviour as either grows — there is only one set of rules, and the mouse
// does not get its own.
func (s State) Click(sq int, src LegalMoveSource, flipped bool) (State, Move, bool) {
	if sq < 0 || sq > 63 {
		return s, Move{}, false
	}
	if s.Mode == ModeTyping || s.Mode == ModePromoting {
		return s, Move{}, false
	}
	s.Cursor = sq
	return s.Handle(Key{Type: KeyEnter}, src, flipped)
}

func (s State) handleCursor(k Key, src LegalMoveSource, flipped bool) (State, Move, bool) {
	if d, ok := directionOf(k); ok {
		s.Cursor = MoveCursor(s.Cursor, d, flipped)
		s.Err = ""
		return s, Move{}, false
	}

	switch {
	case isConfirm(k):
		s.Err = ""
		if !ownPieceAt(src, s.Cursor) {
			return s, Move{}, false
		}
		if len(legalFrom(src, s.Cursor)) == 0 {
			s.Err = view.SquareName(s.Cursor) + " has no legal moves"
			return s, Move{}, false
		}
		s.Mode = ModeHolding
		s.Selected = s.Cursor
		return s, Move{}, false

	case k.Type == KeyEsc:
		s.Err = ""
		return s, Move{}, false

	case k.Type == KeyRune && seedsBuffer(k.Rune):
		s.Mode = ModeTyping
		s.Err = ""
		if k.Rune == '/' {
			s.Buffer = ""
		} else {
			s.Buffer = string(k.Rune)
		}
		return s, Move{}, false
	}
	return s, Move{}, false
}

func (s State) handleHolding(k Key, src LegalMoveSource, flipped bool) (State, Move, bool) {
	if d, ok := directionOf(k); ok {
		s.Cursor = MoveCursor(s.Cursor, d, flipped)
		s.Err = ""
		return s, Move{}, false
	}

	switch {
	case k.Type == KeyEsc:
		return s.cancel(), Move{}, false

	case isConfirm(k):
		s.Err = ""
		candidates := legalBetween(src, s.Selected, s.Cursor)
		switch {
		case len(candidates) == 1 && !candidates[0].IsPromotion:
			return s.submitted(), candidates[0], true
		case len(candidates) > 0:
			// Every candidate between one pair of squares that is not a single
			// quiet move is a promotion choice.
			s.Mode = ModePromoting
			s.Pending = Move{From: s.Selected, To: s.Cursor}
			return s, Move{}, false
		case ownPieceAt(src, s.Cursor) && len(legalFrom(src, s.Cursor)) > 0:
			// Reselecting is never a rejection.
			s.Selected = s.Cursor
			return s, Move{}, false
		default:
			// A mis-aimed drop cancels rather than erroring. Being told off for
			// a slightly-off click feels like a fault; putting the piece back
			// does not.
			return s.cancel(), Move{}, false
		}
	}
	return s, Move{}, false
}

func (s State) handleTyping(k Key, src LegalMoveSource) (State, Move, bool) {
	switch {
	case k.Type == KeyEsc:
		return s.cancel(), Move{}, false

	case k.Type == KeyBackspace:
		if s.Buffer == "" {
			return s.cancel(), Move{}, false
		}
		r := []rune(s.Buffer)
		s.Buffer = string(r[:len(r)-1])
		s.Err = ""
		return s, Move{}, false

	case k.Type == KeyEnter:
		m, err := ParseMove(s.Buffer, src)
		if err != nil {
			// The buffer survives a bad parse: retyping a move you almost got
			// right from scratch is a punishment, not a correction.
			s.Err = err.Error()
			return s, Move{}, false
		}
		return s.submitted(), m, true

	case k.Type == KeySpace:
		return s, Move{}, false

	case k.Type == KeyRune && isNotationRune(k.Rune):
		if len([]rune(s.Buffer)) < maxBuffer {
			s.Buffer += string(k.Rune)
			s.Err = ""
		}
		return s, Move{}, false
	}
	return s, Move{}, false
}

func (s State) handlePromoting(k Key, src LegalMoveSource) (State, Move, bool) {
	switch {
	case k.Type == KeyEsc:
		// Back to holding, not to browsing: the player still has the pawn.
		s.Mode = ModeHolding
		s.Pending = Move{}
		s.Err = ""
		return s, Move{}, false

	case k.Type == KeyRune:
		pt, ok := promotionFromLetter(k.Rune)
		if !ok {
			return s, Move{}, false
		}
		for _, m := range legalBetween(src, s.Pending.From, s.Pending.To) {
			if m.IsPromotion && m.Promotion == pt {
				return s.submitted(), m, true
			}
		}
		return s, Move{}, false
	}
	return s, Move{}, false
}

// cancel puts the piece back and returns to browsing, without an error.
func (s State) cancel() State {
	s.Mode = ModeCursor
	s.Selected = -1
	s.Buffer = ""
	s.Err = ""
	s.Pending = Move{}
	return s
}

// submitted resets after a move has gone to the actor. The cursor stays where
// it is, so a player working in one area of the board keeps their place.
func (s State) submitted() State {
	s.Mode = ModeCursor
	s.Selected = -1
	s.Buffer = ""
	s.Err = ""
	s.Pending = Move{}
	return s
}

// LegalTo is what the renderer should light up: the destinations for whatever
// is currently picked up, and nothing when nothing is.
func (s State) LegalTo(src LegalMoveSource) []int {
	if s.Mode != ModeHolding && s.Mode != ModePromoting {
		return nil
	}
	return LegalDestinations(src, s.Selected)
}

// Preview resolves the typing buffer to a single move, if it names one.
//
// The board highlights that move's squares while it is being typed, which
// turns the typed path into a teaching tool rather than a power-user shortcut:
// you can see what you are about to play before you commit to it.
func (s State) Preview(src LegalMoveSource) (Move, bool) {
	if s.Mode != ModeTyping || strings.TrimSpace(s.Buffer) == "" {
		return Move{}, false
	}
	m, err := ParseMove(s.Buffer, src)
	if err != nil {
		return Move{}, false
	}
	return m, true
}

func directionOf(k Key) (Direction, bool) {
	switch k.Type {
	case KeyUp:
		return Up, true
	case KeyDown:
		return Down, true
	case KeyLeft:
		return Left, true
	case KeyRight:
		return Right, true
	case KeyRune:
		switch k.Rune {
		case 'k':
			return Up, true
		case 'j':
			return Down, true
		case 'h':
			return Left, true
		case 'l':
			return Right, true
		}
	}
	return 0, false
}

func isConfirm(k Key) bool {
	return k.Type == KeyEnter || k.Type == KeySpace || (k.Type == KeyRune && k.Rune == ' ')
}

// seedsBuffer reports whether a key press should open the notation buffer.
//
// Note the one casualty of sharing a keyboard between vim movement and
// notation: lowercase h is a file *and* the vim key for left, and in browsing
// mode movement wins. "/" opens an empty buffer for exactly this reason, so
// "h4" is still typable — press "/", then type it.
func seedsBuffer(r rune) bool {
	if r == '/' {
		return true
	}
	if directionRune(r) {
		return false
	}
	return isNotationRune(r)
}

func directionRune(r rune) bool {
	return r == 'h' || r == 'j' || r == 'k' || r == 'l'
}

func isNotationRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'h', r >= '1' && r <= '8':
		return true
	case r == 'K' || r == 'Q' || r == 'R' || r == 'B' || r == 'N':
		return true
	case r == 'O' || r == 'o' || r == '0' || r == '-':
		return true
	case r == 'x' || r == '=':
		return true
	case r == 'q' || r == 'r' || r == 'n': // lowercase promotion pieces
		return true
	case r == '+' || r == '#':
		return true
	}
	return false
}
