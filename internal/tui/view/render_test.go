package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The string forms of the painters, for tests that read a frame as the text a
// terminal is sent. Production paints a Frame and lays a dialog over it, so none
// of these has a caller outside a test.

func RenderPlay(v PlayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintPlay(v, a, w, h, reg...).String()
}

func RenderGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintGames(v, a, w, h, reg...).String()
}

func RenderHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintHelp(v, a, w, h, reg...).String()
}

func RenderProfile(v ProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintProfile(v, a, w, h, reg...).String()
}

func RenderSetup(v SetupView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintSetup(v, a, w, h, reg...).String()
}

func RenderResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintResult(v, a, w, h, reg...).String()
}

func RenderSpriteSheet(v SpriteSheetView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintSpriteSheet(v, a, w, h, reg...).String()
}

func RenderBoard(v BoardView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintBoard(v, a, w, h, reg...).String()
}

func RenderGameplay(v GameplayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintGameplay(v, a, w, h, reg...).String()
}

// Render is Paint as the string a terminal is sent.
func Render(screen Screen, v any, a theme.Appearance, w, h int, reg ...*hitbox.Registry) (string, error) {
	f, err := Paint(screen, v, a, w, h, reg...)
	return f.String(), err
}
