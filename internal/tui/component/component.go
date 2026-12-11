// Package component renders GAMBIT's bordered controls, tabs, badges,
// context keybars and dialogs from plain, zero-value-safe data.
//
// Every type here is presentation data, not application state: a renderer
// takes a struct and an allocated width/height and returns exactly that many
// display columns and rows, styled by an internal/tui/theme.Look —
// this package renders chrome and frame elements only, never the board, so
// it needs no board theme or size.
//
// Controls and dialogs are drawn onto an internal/tui/canvas: the Draw and
// *Canvas functions paint into a canvas a screen is already composing, and
// the Render functions are the same drawing serialised on its own. Nothing
// in this package reads a terminal, dispatches an action or imports Bubble
// Tea — the gallery and the live model call the same renderers from the same
// literals, which is what keeps a screen previewable without a running game.
package component

import "github.com/mynameis-nigel/ssh-chess/internal/tui/focus"

// Variant is a control's semantic emphasis. It is never used merely to make
// an action look more prominent — Danger in particular is reserved for an
// action that is actually destructive.
type Variant uint8

const (
	Ordinary Variant = iota
	Primary
	Warning
	Danger
	// Success marks a good outcome: a win. Only chips use it so far.
	Success
)

// Control is one bordered, focusable action: a dashboard card, a setup
// choice, or a dialog button. Dialogs reuse this type for their actions
// rather than a separate button type, so every activatable rectangle in the
// interface shares one visual and focus contract.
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

// Tab is one entry in the top-level tab strip.
type Tab struct {
	ID    focus.ID
	Label string
	// Key is the key that switches to the tab, shown before its label: "1".
	Key     string
	Active  bool
	Focused bool
	Locked  bool
}

// KeyHint is one context-bar entry: the key that does something and the
// word describing what.
type KeyHint struct {
	Key, Label string
}

// Dialog is a modal: a title, body copy, a severity, and zero or more
// actions. An error dialog with no actions is valid and dismisses on
// Escape — the renderer must not assume at least one action exists.
type Dialog struct {
	Title string
	// Badge is a quiet label at the right of the title row, for a state that
	// asks nothing of the player: "IN BETA".
	Badge string
	Body  string
	// Keys are rows of a key and what it does, under the body, with the keys in
	// brass: the same help the Help page shows.
	Keys    []KeyHint
	Variant Variant
	Actions []Control
	// ActionHeight is how tall each action is drawn. Zero is the usual
	// three-row card; a dialog whose actions carry a picture asks for more.
	ActionHeight int
}
