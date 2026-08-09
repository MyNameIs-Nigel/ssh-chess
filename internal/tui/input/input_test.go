package input

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

func enter() Key     { return Key{Type: KeyEnter} }
func esc() Key       { return Key{Type: KeyEsc} }
func backspace() Key { return Key{Type: KeyBackspace} }

// TestTransitionTable exercises every row of the state machine's documented
// transition table.
func TestTransitionTable(t *testing.T) {
	src := newFake()

	cases := []struct {
		name       string
		start      State
		key        Key
		wantMode   Mode
		wantSubmit string // UCI, or "" for no submission
		check      func(*testing.T, State)
	}{
		{
			name:     "cursor: arrows move",
			start:    New(sq("e4")),
			key:      Key{Type: KeyUp},
			wantMode: ModeCursor,
			check: func(t *testing.T, s State) {
				if s.Cursor != sq("e5") {
					t.Fatalf("cursor at %s, want e5", view.SquareName(s.Cursor))
				}
			},
		},
		{
			name:     "cursor: vim keys move",
			start:    New(sq("e4")),
			key:      RuneKey('h'),
			wantMode: ModeCursor,
			check: func(t *testing.T, s State) {
				if s.Cursor != sq("d4") {
					t.Fatalf("cursor at %s, want d4", view.SquareName(s.Cursor))
				}
			},
		},
		{
			name:     "cursor: enter on own piece with legal moves picks it up",
			start:    New(sq("b1")),
			key:      enter(),
			wantMode: ModeHolding,
			check: func(t *testing.T, s State) {
				if s.Selected != sq("b1") {
					t.Fatalf("selected %s, want b1", view.SquareName(s.Selected))
				}
			},
		},
		{
			name:     "cursor: space picks up too",
			start:    New(sq("b1")),
			key:      Key{Type: KeySpace},
			wantMode: ModeHolding,
		},
		{
			name:     "cursor: enter on own piece with no legal moves stays and explains",
			start:    New(sq("c8")), // a black piece — not ours at all
			key:      enter(),
			wantMode: ModeCursor,
		},
		{
			name:     "cursor: enter on an empty square does nothing",
			start:    New(sq("d4")),
			key:      enter(),
			wantMode: ModeCursor,
		},
		{
			name:     "cursor: a notation rune opens the buffer, seeded",
			start:    New(sq("e4")),
			key:      RuneKey('N'),
			wantMode: ModeTyping,
			check: func(t *testing.T, s State) {
				if s.Buffer != "N" {
					t.Fatalf("buffer = %q, want N", s.Buffer)
				}
			},
		},
		{
			name:     "cursor: slash opens an empty buffer",
			start:    New(sq("e4")),
			key:      RuneKey('/'),
			wantMode: ModeTyping,
			check: func(t *testing.T, s State) {
				if s.Buffer != "" {
					t.Fatalf("buffer = %q, want empty", s.Buffer)
				}
			},
		},
		{
			name:       "holding: enter on a legal destination submits",
			start:      holding(sq("b1"), sq("d2")),
			key:        enter(),
			wantMode:   ModeCursor,
			wantSubmit: "b1d2",
		},
		{
			name:     "holding: enter on another own piece reselects",
			start:    holding(sq("b1"), sq("a1")),
			key:      enter(),
			wantMode: ModeHolding,
			check: func(t *testing.T, s State) {
				if s.Selected != sq("a1") {
					t.Fatalf("selected %s, want a1 — reselecting is never a rejection",
						view.SquareName(s.Selected))
				}
			},
		},
		{
			name:     "holding: enter on an illegal destination cancels without an error",
			start:    holding(sq("b1"), sq("h8")),
			key:      enter(),
			wantMode: ModeCursor,
			check: func(t *testing.T, s State) {
				if s.Err != "" {
					t.Fatalf("Err = %q, want silence — a mis-aimed drop is not a mistake", s.Err)
				}
				if s.Selected != -1 {
					t.Fatal("the piece is still held after a cancel")
				}
			},
		},
		{
			name:     "holding: esc cancels",
			start:    holding(sq("b1"), sq("d2")),
			key:      esc(),
			wantMode: ModeCursor,
		},
		{
			name:     "holding: arrows still move the cursor",
			start:    holding(sq("b1"), sq("d2")),
			key:      Key{Type: KeyLeft},
			wantMode: ModeHolding,
			check: func(t *testing.T, s State) {
				if s.Cursor != sq("c2") {
					t.Fatalf("cursor at %s, want c2", view.SquareName(s.Cursor))
				}
				if s.Selected != sq("b1") {
					t.Fatal("moving the cursor dropped the piece")
				}
			},
		},
		{
			name:       "holding: a promotion destination opens the promotion picker",
			start:      holding(sq("b7"), sq("b8")),
			key:        enter(),
			wantMode:   ModePromoting,
			wantSubmit: "",
			check: func(t *testing.T, s State) {
				if s.Pending.From != sq("b7") || s.Pending.To != sq("b8") {
					t.Fatalf("pending = %v, want b7b8", s.Pending)
				}
			},
		},
		{
			name:       "typing: enter parses and submits",
			start:      typing("Nbd2"),
			key:        enter(),
			wantMode:   ModeCursor,
			wantSubmit: "b1d2",
		},
		{
			name:     "typing: a bad parse keeps the buffer and explains",
			start:    typing("Nd2"),
			key:      enter(),
			wantMode: ModeTyping,
			check: func(t *testing.T, s State) {
				if s.Buffer != "Nd2" {
					t.Fatalf("buffer = %q, want it kept — retyping from scratch is a punishment", s.Buffer)
				}
				if !strings.Contains(s.Err, "ambiguous") {
					t.Fatalf("Err = %q, want an ambiguity", s.Err)
				}
			},
		},
		{
			name:     "typing: esc clears and returns to browsing",
			start:    typing("Nbd"),
			key:      esc(),
			wantMode: ModeCursor,
			check: func(t *testing.T, s State) {
				if s.Buffer != "" {
					t.Fatalf("buffer = %q, want it cleared", s.Buffer)
				}
			},
		},
		{
			name:     "typing: backspace trims",
			start:    typing("Nbd2"),
			key:      backspace(),
			wantMode: ModeTyping,
			check: func(t *testing.T, s State) {
				if s.Buffer != "Nbd" {
					t.Fatalf("buffer = %q, want Nbd", s.Buffer)
				}
			},
		},
		{
			name:     "typing: backspace on an empty buffer leaves typing",
			start:    typing(""),
			key:      backspace(),
			wantMode: ModeCursor,
		},
		{
			name:     "typing: a notation rune appends",
			start:    typing("Nb"),
			key:      RuneKey('d'),
			wantMode: ModeTyping,
			check: func(t *testing.T, s State) {
				if s.Buffer != "Nbd" {
					t.Fatalf("buffer = %q, want Nbd", s.Buffer)
				}
			},
		},
		{
			name:       "promoting: a piece letter submits",
			start:      promoting(sq("b7"), sq("b8")),
			key:        RuneKey('n'),
			wantMode:   ModeCursor,
			wantSubmit: "b7b8n",
		},
		{
			name:       "promoting: uppercase works too",
			start:      promoting(sq("b7"), sq("b8")),
			key:        RuneKey('Q'),
			wantMode:   ModeCursor,
			wantSubmit: "b7b8q",
		},
		{
			name:     "promoting: esc goes back to holding, not to browsing",
			start:    promoting(sq("b7"), sq("b8")),
			key:      esc(),
			wantMode: ModeHolding,
		},
		{
			name:     "promoting: an unrelated key is ignored",
			start:    promoting(sq("b7"), sq("b8")),
			key:      RuneKey('z'),
			wantMode: ModePromoting,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, m, submitted := c.start.Handle(c.key, src, false)

			if got.Mode != c.wantMode {
				t.Fatalf("mode = %v, want %v", got.Mode, c.wantMode)
			}
			if c.wantSubmit == "" {
				if submitted {
					t.Fatalf("submitted %s, want nothing", m.UCI())
				}
			} else {
				if !submitted {
					t.Fatalf("nothing submitted, want %s", c.wantSubmit)
				}
				if m.UCI() != c.wantSubmit {
					t.Fatalf("submitted %s, want %s", m.UCI(), c.wantSubmit)
				}
			}
			if c.check != nil {
				c.check(t, got)
			}
		})
	}
}

// TestPickingUpAPieceWithNoLegalMoves is called out separately because the
// state must not change and the player must be told why.
func TestPickingUpAPieceWithNoLegalMoves(t *testing.T) {
	src := newFake()
	// h1 is empty in the fixture; e1's king has a move, so use a white piece
	// with none: the rook on a1 has a3, so build a source without it.
	stuck := newFake()
	stuck.moves = nil

	got, _, submitted := New(sq("a1")).Handle(enter(), stuck, false)
	if submitted {
		t.Fatal("a piece with no legal moves submitted something")
	}
	if got.Mode != ModeCursor {
		t.Fatalf("mode = %v, want it unchanged", got.Mode)
	}
	if got.Err == "" {
		t.Fatal("no message explaining why nothing happened")
	}
	if !strings.Contains(got.Err, "a1") {
		t.Fatalf("Err = %q, want it to name the square", got.Err)
	}
	_ = src
}

// TestClickIsCursorPlusEnter is what stops mouse behaviour drifting away from
// keyboard behaviour: there is one set of rules and the mouse does not get its
// own.
func TestClickIsCursorPlusEnter(t *testing.T) {
	src := newFake()

	clicked, clickMove, clickOK := New(sq("h8")).Click(sq("b1"), src, false)
	keyed, keyMove, keyOK := New(sq("b1")).Handle(enter(), src, false)

	if clicked.Mode != keyed.Mode || clicked.Selected != keyed.Selected {
		t.Fatalf("click produced %+v, keyboard produced %+v", clicked, keyed)
	}
	if clickOK != keyOK || clickMove != keyMove {
		t.Fatal("click and keyboard disagreed about submission")
	}

	// And a click on an illegal destination while holding cancels, exactly as
	// the keyboard does.
	cancelled, _, submitted := holding(sq("b1"), sq("d2")).Click(sq("h8"), src, false)
	if submitted {
		t.Fatal("clicking an illegal destination submitted a move")
	}
	if cancelled.Mode != ModeCursor || cancelled.Err != "" {
		t.Fatalf("clicking an illegal destination gave %+v, want a silent cancel", cancelled)
	}
}

func TestClickIgnoredWhileTypingOrPromoting(t *testing.T) {
	src := newFake()
	for _, s := range []State{typing("Nb"), promoting(sq("b7"), sq("b8"))} {
		got, _, submitted := s.Click(sq("d2"), src, false)
		if submitted {
			t.Fatal("a click submitted a move from a modal state")
		}
		if got != s {
			t.Fatalf("a click changed a modal state: %+v", got)
		}
	}
	// Out-of-range clicks are ignored everywhere.
	if _, _, ok := New(0).Click(-1, src, false); ok {
		t.Fatal("an off-board click submitted a move")
	}
}

func TestBufferIsCapped(t *testing.T) {
	s := typing("")
	for i := 0; i < 50; i++ {
		s, _, _ = s.Handle(RuneKey('e'), newFake(), false)
	}
	if len([]rune(s.Buffer)) > maxBuffer {
		t.Fatalf("buffer grew to %d runes, cap is %d", len([]rune(s.Buffer)), maxBuffer)
	}
}

func TestLegalToOnlyWhileHolding(t *testing.T) {
	src := newFake()

	if got := New(sq("b1")).LegalTo(src); got != nil {
		t.Fatalf("browsing highlights destinations: %v", got)
	}
	got := holding(sq("b1"), sq("b1")).LegalTo(src)
	if len(got) != 1 || got[0] != sq("d2") {
		t.Fatalf("holding b1 highlights %v, want just d2", got)
	}
}

// TestPreviewResolvesWhileTyping is what turns the typed path into a teaching
// tool: you see what you are about to play before you commit to it.
func TestPreviewResolvesWhileTyping(t *testing.T) {
	src := newFake()

	m, ok := typing("Nbd2").Preview(src)
	if !ok || m.UCI() != "b1d2" {
		t.Fatalf("Preview(Nbd2) = %v/%v, want b1d2", m.UCI(), ok)
	}
	if _, ok := typing("Nd2").Preview(src); ok {
		t.Fatal("an ambiguous buffer previewed a move")
	}
	if _, ok := typing("N").Preview(src); ok {
		t.Fatal("an incomplete buffer previewed a move")
	}
	if _, ok := typing("").Preview(src); ok {
		t.Fatal("an empty buffer previewed a move")
	}
	if _, ok := New(sq("e4")).Preview(src); ok {
		t.Fatal("browsing previewed a move")
	}
}

func TestNewClampsCursor(t *testing.T) {
	if got := New(-1).Cursor; got != 0 {
		t.Fatalf("New(-1).Cursor = %d, want 0", got)
	}
	if got := New(999).Cursor; got != 63 {
		t.Fatalf("New(999).Cursor = %d, want 63", got)
	}
	if New(0).Selected != -1 {
		t.Fatal("a fresh state has something selected")
	}
}

func holding(selected, cursor int) State {
	return State{Mode: ModeHolding, Cursor: cursor, Selected: selected}
}

func typing(buf string) State {
	return State{Mode: ModeTyping, Cursor: sq("e4"), Selected: -1, Buffer: buf}
}

func promoting(from, to int) State {
	return State{
		Mode: ModePromoting, Cursor: to, Selected: from,
		Pending: Move{From: from, To: to},
	}
}
