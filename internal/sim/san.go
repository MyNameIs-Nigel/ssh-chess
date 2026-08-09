package sim

import "strings"

// SAN renders a move in standard algebraic notation, in the position it is
// played from.
//
// The position is required because SAN is context-sensitive: "Nd2" is only a
// legal name for a move if no other knight can reach d2, and the check and
// mate suffixes depend on what the move does to the opponent. Disambiguation
// is the part that goes wrong, which is why the round-trip test drives
// ParseMove(SAN(p, mv)) over every legal move of a 200-position corpus.
func SAN(p Position, mv Move) string {
	var b strings.Builder
	b.Grow(8)

	mover := p.At(mv.From)
	switch {
	case mv.Flags.Has(FlagCastle):
		if FileOf(mv.To) == 2 {
			b.WriteString("O-O-O")
		} else {
			b.WriteString("O-O")
		}
	case mover.Type == Pawn:
		if mv.IsCapture() {
			b.WriteByte(byte('a' + FileOf(mv.From)))
			b.WriteByte('x')
		}
		b.WriteString(SquareName(mv.To))
		if mv.IsPromotion() {
			b.WriteByte('=')
			b.WriteByte(mv.Promotion.Letter())
		}
	default:
		b.WriteByte(mover.Type.Letter())
		b.WriteString(disambiguate(p, mv, mover))
		if mv.IsCapture() {
			b.WriteByte('x')
		}
		b.WriteString(SquareName(mv.To))
	}

	b.WriteString(checkSuffix(makeMove(p, mv)))
	return b.String()
}

// disambiguate returns the shortest origin hint that separates mv from every
// other legal move of the same piece type to the same square: nothing when it
// stands alone, the file when that is unique, the rank when the file is not,
// and the whole square when neither is.
func disambiguate(p Position, mv Move, mover Piece) string {
	var rivals []Move
	for _, other := range LegalMoves(p) {
		if other.To != mv.To || other.From == mv.From {
			continue
		}
		if pc := p.At(other.From); pc.Type != mover.Type || pc.Color != mover.Color {
			continue
		}
		rivals = append(rivals, other)
	}
	if len(rivals) == 0 {
		return ""
	}

	fileClash, rankClash := false, false
	for _, other := range rivals {
		if FileOf(other.From) == FileOf(mv.From) {
			fileClash = true
		}
		if RankOf(other.From) == RankOf(mv.From) {
			rankClash = true
		}
	}
	name := SquareName(mv.From)
	switch {
	case !fileClash:
		return name[:1]
	case !rankClash:
		return name[1:]
	default:
		return name
	}
}

// checkSuffix is "#" for mate, "+" for check, "" otherwise, given the position
// the move produced.
func checkSuffix(after Position) string {
	if !InCheck(after) {
		return ""
	}
	if len(LegalMoves(after)) == 0 {
		return "#"
	}
	return "+"
}

// SANList renders a game's moves as SAN, in order. It replays from the start
// because SAN needs the position each move was played in.
func SANList(g Game) []string {
	out := make([]string, 0, len(g.Moves))
	p := g.Start
	for _, mv := range g.Moves {
		out = append(out, SAN(p, mv))
		p = makeMove(p, mv)
	}
	return out
}
