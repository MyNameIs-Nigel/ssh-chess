package sim

import (
	"sort"
	"strings"
	"testing"
)

// uciSet renders a move list as a sorted, comparable string.
func uciSet(moves []Move) string {
	out := make([]string, len(moves))
	for i, mv := range moves {
		out[i] = UCI(mv)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func hasUCI(moves []Move, want string) bool {
	for _, mv := range moves {
		if UCI(mv) == want {
			return true
		}
	}
	return false
}

func legalFrom(t *testing.T, fen string) (Position, []Move) {
	t.Helper()
	p, err := ParseFEN(fen)
	if err != nil {
		t.Fatalf("ParseFEN(%q): %v", fen, err)
	}
	return p, LegalMoves(p)
}

func TestCastlingBasics(t *testing.T) {
	p, moves := legalFrom(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	if !hasUCI(moves, "e1g1") || !hasUCI(moves, "e1c1") {
		t.Fatalf("both white castles must be legal, got %s", uciSet(moves))
	}

	// The rook travels with the king, and the rights go with it.
	var kingside Move
	for _, mv := range moves {
		if UCI(mv) == "e1g1" {
			kingside = mv
		}
	}
	if !kingside.Flags.Has(FlagCastle) {
		t.Error("e1g1 must carry FlagCastle")
	}
	after := makeMove(p, kingside)
	if after.At(6).Type != King || after.At(5).Type != Rook {
		t.Errorf("after O-O want king g1 and rook f1, got %s", FEN(after))
	}
	if after.At(4).IsEmpty() != true || !after.At(7).IsEmpty() {
		t.Errorf("after O-O e1 and h1 must be empty, got %s", FEN(after))
	}
	if after.Castling.Has(WhiteKingside) || after.Castling.Has(WhiteQueenside) {
		t.Errorf("after O-O white keeps rights: %s", after.Castling)
	}
	if !after.Castling.Has(BlackKingside | BlackQueenside) {
		t.Errorf("after O-O black must keep its rights: %s", after.Castling)
	}
}

func TestCastlingThroughCheckIsIllegal(t *testing.T) {
	// A black rook on f2 covers f1, the square the king crosses on O-O.
	// Queenside is untouched, which is what proves the test is testing the
	// transit square and not just "castling is off".
	_, moves := legalFrom(t, "4k3/8/8/8/8/8/5r2/R3K2R w KQ - 0 1")
	if hasUCI(moves, "e1g1") {
		t.Errorf("O-O through an attacked f1 must be illegal: %s", uciSet(moves))
	}
	if !hasUCI(moves, "e1c1") {
		t.Errorf("O-O-O is unaffected and must stay legal: %s", uciSet(moves))
	}
}

func TestCastlingOutOfCheckIsIllegal(t *testing.T) {
	_, moves := legalFrom(t, "4k3/8/8/8/8/8/4r3/R3K2R w KQ - 0 1")
	if hasUCI(moves, "e1g1") || hasUCI(moves, "e1c1") {
		t.Errorf("castling out of check must be illegal: %s", uciSet(moves))
	}
}

func TestCastlingIntoCheckIsIllegal(t *testing.T) {
	_, moves := legalFrom(t, "4k3/8/8/8/8/8/6r1/R3K2R w KQ - 0 1")
	if hasUCI(moves, "e1g1") {
		t.Errorf("O-O onto an attacked g1 must be illegal: %s", uciSet(moves))
	}
	if !hasUCI(moves, "e1c1") {
		t.Errorf("O-O-O is unaffected and must stay legal: %s", uciSet(moves))
	}
}

func TestQueensideCastlingOnlyNeedsBFileEmpty(t *testing.T) {
	// b1 must be vacant but the king never crosses it, so an attack on b1
	// does not prevent O-O-O. Getting this backwards is a classic.
	_, moves := legalFrom(t, "1r2k3/8/8/8/8/8/8/R3K2R w KQ - 0 1")
	if !hasUCI(moves, "e1c1") {
		t.Errorf("an attack on b1 must not prevent O-O-O: %s", uciSet(moves))
	}

	// A man standing on b1 does prevent it.
	_, blocked := legalFrom(t, "4k3/8/8/8/8/8/8/RN2K2R w KQ - 0 1")
	if hasUCI(blocked, "e1c1") {
		t.Errorf("a knight on b1 must block O-O-O: %s", uciSet(blocked))
	}
}

func TestCastlingRightsLostWhenRookIsCaptured(t *testing.T) {
	// The case everyone forgets: the rook is taken on its home square, so it
	// is the *destination* of the capture that clears the right.
	p, moves := legalFrom(t, "4k3/8/8/8/8/8/6b1/R3K2R b KQ - 0 1")
	var capture Move
	for _, mv := range moves {
		if UCI(mv) == "g2h1" {
			capture = mv
		}
	}
	if capture.IsNull() {
		t.Fatalf("Bxh1 must be legal: %s", uciSet(moves))
	}
	after := makeMove(p, capture)
	if after.Castling.Has(WhiteKingside) {
		t.Errorf("capturing the h1 rook must clear WhiteKingside, rights are %s", after.Castling)
	}
	if !after.Castling.Has(WhiteQueenside) {
		t.Errorf("the a1 rook is untouched, WhiteQueenside must survive: %s", after.Castling)
	}
}

func TestCastlingRightsLostWhenRookMoves(t *testing.T) {
	p, moves := legalFrom(t, "4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1")
	for _, tc := range []struct {
		uci  string
		lost CastleRights
		kept CastleRights
	}{
		{"h1h2", WhiteKingside, WhiteQueenside},
		{"a1a2", WhiteQueenside, WhiteKingside},
	} {
		var mv Move
		for _, cand := range moves {
			if UCI(cand) == tc.uci {
				mv = cand
			}
		}
		if mv.IsNull() {
			t.Fatalf("%s must be legal", tc.uci)
		}
		after := makeMove(p, mv)
		if after.Castling.Has(tc.lost) {
			t.Errorf("after %s rights are %s, want %s gone", tc.uci, after.Castling, tc.lost)
		}
		if !after.Castling.Has(tc.kept) {
			t.Errorf("after %s rights are %s, want %s kept", tc.uci, after.Castling, tc.kept)
		}
	}
}

func TestKingMoveClearsBothRights(t *testing.T) {
	p, moves := legalFrom(t, "4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1")
	var mv Move
	for _, cand := range moves {
		if UCI(cand) == "e1e2" {
			mv = cand
		}
	}
	if mv.IsNull() {
		t.Fatal("Ke2 must be legal")
	}
	if after := makeMove(p, mv); after.Castling != 0 {
		t.Errorf("a king move must clear both rights, got %s", after.Castling)
	}
}

func TestEnPassantCapture(t *testing.T) {
	p, moves := legalFrom(t, "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	if !hasUCI(moves, "e5d6") {
		t.Fatalf("en passant e5xd6 must be legal: %s", uciSet(moves))
	}
	var ep Move
	for _, mv := range moves {
		if UCI(mv) == "e5d6" {
			ep = mv
		}
	}
	if !ep.Flags.Has(FlagEnPassant) || !ep.IsCapture() {
		t.Errorf("en passant must carry FlagEnPassant|FlagCapture, got %b", ep.Flags)
	}
	after := makeMove(p, ep)
	if !after.At(35).IsEmpty() { // d5
		t.Errorf("en passant must remove the pawn on d5: %s", FEN(after))
	}
	if after.At(43).Type != Pawn { // d6
		t.Errorf("en passant must land the pawn on d6: %s", FEN(after))
	}
	if after.HalfMove != 0 {
		t.Errorf("a pawn capture resets the halfmove clock, got %d", after.HalfMove)
	}
}

func TestEnPassantOnlyImmediatelyAfterADoublePush(t *testing.T) {
	// Same material, no en-passant target: the capture is simply not there.
	_, moves := legalFrom(t, "4k3/8/8/3pP3/8/8/8/4K3 w - - 0 1")
	if hasUCI(moves, "e5d6") {
		t.Errorf("without an ep target the capture must not exist: %s", uciSet(moves))
	}
}

func TestEnPassantExposingTheKingAlongTheRankIsIllegal(t *testing.T) {
	// The classic. Black king a4, black pawn c4, white pawn d4 fresh from a
	// double push, white rook h4. Taking en passant empties c4 *and* d4 in
	// one move, and the rook then sees the king along rank 4.
	_, moves := legalFrom(t, "8/8/8/8/k1pP3R/8/8/4K3 b - d3 0 1")
	if hasUCI(moves, "c4d3") {
		t.Errorf("en passant that exposes the king along the rank must be illegal: %s", uciSet(moves))
	}
	if !hasUCI(moves, "c4c3") {
		t.Errorf("the ordinary push is still legal: %s", uciSet(moves))
	}
}

func TestDoublePushSetsTheEnPassantTarget(t *testing.T) {
	p, moves := legalFrom(t, StartFEN)
	var push Move
	for _, mv := range moves {
		if UCI(mv) == "e2e4" {
			push = mv
		}
	}
	if !push.Flags.Has(FlagDoublePush) {
		t.Fatal("e2e4 must carry FlagDoublePush")
	}
	after := makeMove(p, push)
	if want, _ := ParseSquareName("e3"); after.EnPassant != want {
		t.Errorf("ep target = %s, want e3", SquareName(after.EnPassant))
	}
	// And it is gone one ply later.
	reply := LegalMoves(after)[0]
	if two := makeMove(after, reply); two.EnPassant != -1 {
		t.Errorf("ep target survived a ply: %s", SquareName(two.EnPassant))
	}
}

func TestPromotionsGenerateAllFourPieces(t *testing.T) {
	// c7 can push to c8 or capture the knight on b8; both promote, so eight
	// moves in total and every piece appears twice.
	_, moves := legalFrom(t, "1n2k3/2P5/8/8/8/8/8/4K3 w - - 0 1")
	want := "c7b8b c7b8n c7b8q c7b8r c7c8b c7c8n c7c8q c7c8r"
	var promos []Move
	for _, mv := range moves {
		if mv.IsPromotion() {
			promos = append(promos, mv)
		}
	}
	if got := uciSet(promos); got != want {
		t.Errorf("promotions = %q, want %q", got, want)
	}
	for _, mv := range promos {
		if FileOf(mv.To) == 1 && !mv.IsCapture() {
			t.Errorf("%s takes a knight and must be a capture", UCI(mv))
		}
	}
}

func TestPromotionReplacesThePawn(t *testing.T) {
	p, moves := legalFrom(t, "1n2k3/2P5/8/8/8/8/8/4K3 w - - 0 1")
	for _, mv := range moves {
		if UCI(mv) != "c7b8n" {
			continue
		}
		after := makeMove(p, mv)
		if got := after.At(57); got.Type != Knight || got.Color != White {
			t.Fatalf("underpromotion put %v on b8", got)
		}
		if !after.At(50).IsEmpty() {
			t.Fatal("the pawn must leave c7")
		}
		return
	}
	t.Fatal("c7b8n was not generated")
}

func TestPinnedPieceCannotMove(t *testing.T) {
	// The knight on e2 is pinned to the king on e1 by the rook on e8.
	_, moves := legalFrom(t, "4r2k/8/8/8/8/8/4N3/4K3 w - - 0 1")
	for _, mv := range moves {
		if mv.From == 12 { // e2
			t.Errorf("the pinned knight must not move: %s", UCI(mv))
		}
	}
}

func TestCheckMustBeAnswered(t *testing.T) {
	// Rook on e8 checks the king on e1: block, capture or run, nothing else.
	_, moves := legalFrom(t, "4r2k/8/8/8/8/8/8/R3K3 w Q - 0 1")
	got := uciSet(moves)
	for _, mv := range moves {
		after := makeMove(MustParseFEN("4r2k/8/8/8/8/8/8/R3K3 w Q - 0 1"), mv)
		if colorInCheck(after, White) {
			t.Fatalf("%s leaves the king in check (list: %s)", UCI(mv), got)
		}
	}
	if hasUCI(moves, "e1c1") {
		t.Errorf("castling out of check must not appear: %s", got)
	}
}

func TestPseudoLegalIncludesWhatLegalDrops(t *testing.T) {
	p := MustParseFEN("4r2k/8/8/8/8/8/4N3/4K3 w - - 0 1")
	pseudo, legal := PseudoLegalMoves(p), LegalMoves(p)
	if len(pseudo) <= len(legal) {
		t.Fatalf("pseudo-legal (%d) must exceed legal (%d) in a pinned position", len(pseudo), len(legal))
	}
}

func TestIncrementalHashMatchesRecomputation(t *testing.T) {
	// A wrong incremental hash silently corrupts repetition detection, which
	// then silently draws or fails to draw a real game. Walk a few thousand
	// positions and check every one.
	var walk func(p Position, depth int)
	walk = func(p Position, depth int) {
		if p.Hash != ComputeHash(p) {
			t.Fatalf("incremental hash %#x != computed %#x for %s", p.Hash, ComputeHash(p), FEN(p))
		}
		if depth == 0 {
			return
		}
		for _, mv := range LegalMoves(p) {
			walk(makeMove(p, mv), depth-1)
		}
	}
	for _, fen := range []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
	} {
		walk(MustParseFEN(fen), 3)
	}
}

// TestMakeUnmakeSymmetry is trivially true because Position is a value type —
// which is the point. The test exists so that a future "optimisation" to
// in-place mutation cannot land without deleting an explicit assertion.
func TestMakeUnmakeSymmetry(t *testing.T) {
	for _, fen := range []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"8/8/8/8/k1pP3R/8/8/4K3 b - d3 0 1",
	} {
		p := MustParseFEN(fen)
		before := p
		for _, mv := range LegalMoves(p) {
			_ = makeMove(p, mv)
			if p != before {
				t.Fatalf("makeMove mutated its argument playing %s in %s", UCI(mv), fen)
			}
		}
	}
}

// TestLegalityIsSymmetricUnderMirroring catches asymmetric pawn and castling
// code: flip the board vertically, swap the colours, and the move count must
// not change.
func TestLegalityIsSymmetricUnderMirroring(t *testing.T) {
	for _, fen := range []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
		"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1",
	} {
		p := MustParseFEN(fen)
		m := mirror(p)
		if got, want := len(LegalMoves(m)), len(LegalMoves(p)); got != want {
			t.Errorf("%s: mirrored move count %d != %d\nmirror: %s", fen, got, want, FEN(m))
		}
		if n := Perft(m, 3); n != Perft(p, 3) {
			t.Errorf("%s: mirrored perft(3) %d != %d", fen, n, Perft(p, 3))
		}
	}
}

// mirror flips a position vertically and swaps the colours, producing a
// position that must have exactly the same legal moves in mirror image.
func mirror(p Position) Position {
	m := EmptyBoard()
	for sq := 0; sq < 64; sq++ {
		pc := p.Squares[sq]
		if pc.IsEmpty() {
			continue
		}
		dst := Square(FileOf(sq), 7-RankOf(sq))
		m.Squares[dst] = Piece{Type: pc.Type, Color: pc.Color.Opposite()}
	}
	m.ToMove = p.ToMove.Opposite()
	if p.Castling.Has(WhiteKingside) {
		m.Castling |= BlackKingside
	}
	if p.Castling.Has(WhiteQueenside) {
		m.Castling |= BlackQueenside
	}
	if p.Castling.Has(BlackKingside) {
		m.Castling |= WhiteKingside
	}
	if p.Castling.Has(BlackQueenside) {
		m.Castling |= WhiteQueenside
	}
	if OnBoard(p.EnPassant) {
		m.EnPassant = Square(FileOf(p.EnPassant), 7-RankOf(p.EnPassant))
	}
	m.HalfMove, m.FullMove = p.HalfMove, p.FullMove
	m.Hash = ComputeHash(m)
	return m
}
