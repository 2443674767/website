package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func cardPos(n int) arcadePosition {
	return arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, n)}
}

func cardMove(choice string, x, y int) arcadeRequest {
	return arcadeRequest{Choice: choice, X: &x, Y: &y}
}

func fetchCardView(t *testing.T, h http.Handler, room, token string) cardPartyView {
	t.Helper()
	req := httptest.NewRequest("POST", arcadeURL, strings.NewReader(fmt.Sprintf(gomokuState, room, token)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var state struct{ Detail json.RawMessage }
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 {
		t.Fatalf("state: %v, %d", err, w.Code)
	}
	dec := json.NewDecoder(strings.NewReader(string(state.Detail)))
	dec.DisallowUnknownFields()
	var d cardPartyView
	if err := dec.Decode(&d); err != nil {
		t.Fatalf("unexpected card data in view: %v", err)
	}
	return d
}

func TestCardPartyRoomsPlayPrivateHandsToFinish(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	for _, game := range []string{"crazy8", "oldmaid", "gofish"} {
		for n := 2; n <= 6; n++ {
			t.Run(fmt.Sprintf("%s/%d", game, n), func(t *testing.T) {
				room := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":%q}`, game)
				tokens := []string{room.Token}
				for len(tokens) < n {
					seat := gameCall(t, h, arcadeURL, 200, gomokuJoin, room.Room)
					tokens = append(tokens, seat.Token)
				}
				current := gameCall(t, h, arcadeURL, 200, `{"action":"start","room":%q,"token":%q}`, room.Room, room.Token)
				seen := map[int]bool{}
				for i, token := range tokens {
					view := fetchCardView(t, h, room.Room, token)
					if len(view.Counts) != n || view.Counts[i] != len(view.Hand) {
						t.Fatal("hand count mismatch")
					}
					for _, c := range view.Hand {
						if seen[c] {
							t.Fatal("card exposed in two hands")
						}
						seen[c] = true
					}
				}
				random := rand.New(rand.NewPCG(27, uint64(n)))
				const move = `{"action":"move","room":%q,"token":%q,"choice":%q,"x":%d,"y":%d}`
				for turn := 0; current.Status == "playing"; turn++ {
					if turn >= 5000 {
						t.Fatal("stalled game")
					}
					token := tokens[current.Turn-1]
					d := fetchCardView(t, h, room.Room, token)
					x, y, choice := 0, 0, ""
					switch game {
					case "crazy8":
						choice = "draw"
						for _, card := range d.Hand {
							if card%13 == 7 || card%13 == *d.Top%13 || card/13 == *d.Suit {
								choice = "play"
								x = card
								y = random.IntN(4)
								break
							}
						}
					case "oldmaid":
						tar := current.Turn % n
						for d.Counts[tar] == 0 {
							tar = (tar + 1) % n
						}
						choice, x = "take", random.IntN(d.Counts[tar])
					case "gofish":
						tar := random.IntN(n)
						for tar+1 == current.Turn || d.Counts[tar] == 0 {
							tar = (tar + 1) % n
						}
						choice, x, y = "ask", tar+1, d.Hand[random.IntN(len(d.Hand))]%13
					}
					current = gameCall(t, h, arcadeURL, 200, move, room.Room, token, choice, x, y)
				}
				if current.Status != "won" && current.Status != "draw" {
					t.Fatalf("bad result %+v", current)
				}
			})
		}
	}
}

func TestMaidRedealsOpeningWithOnlyJokerLeft(t *testing.T) {
	p := cardPos(2)
	g := &cardParty{game: "oldmaid", hands: make([][]int, 2), stock: make([]int, 0, 53)}
	for i := range 26 {
		g.stock = append(g.stock, i, 26+i)
	}
	g.stock = append(g.stock, 52)
	g.dealMaid(&p)
	if len(g.hands[0]) == 0 || len(g.hands[1]) == 0 || p.Status != "playing" {
		t.Fatal("all-paired opening ended before play")
	}
}

func TestCrazyEightsSuitAndBlockedFinish(t *testing.T) {
	p := cardPos(2)
	g := &cardParty{game: "crazy8", hands: [][]int{{7, 2}, {27, 15}}, top: 5, suit: 0}
	if msg := g.act(&p, 1, cardMove("play", 7, 5)); msg == "" || len(g.hands[0]) != 2 || p.Turn != 1 {
		t.Fatal("invalid suit changed turn")
	}
	if msg := g.act(&p, 1, cardMove("draw", 0, 0)); msg == "" {
		t.Fatal("could draw with a playable card")
	}
	if msg := g.act(&p, 1, cardMove("play", 7, 3)); msg != "" || g.suit != 3 {
		t.Fatal(msg)
	}
	for _, side := range []int{2, 1} {
		if msg := g.act(&p, side, cardMove("draw", 0, 0)); msg != "" {
			t.Fatal(msg)
		}
	}
	if p.Winner != 1 || p.Status != "won" {
		t.Fatalf("blocked finish %+v", p)
	}
}

func TestOldMaidDrawSkipsEmptyAndFindsJoker(t *testing.T) {
	p := cardPos(4)
	p.Scores[1] = 4
	g := &cardParty{game: "oldmaid", hands: [][]int{{5}, nil, {18}, {52}}}
	if msg := g.act(&p, 1, cardMove("take", 1, 0)); msg == "" || p.Turn != 1 {
		t.Fatal("invalid hidden slot accepted")
	}
	if msg := g.act(&p, 1, cardMove("take", 0, 0)); msg != "" {
		t.Fatal(msg)
	}
	if p.Winner != 2 || p.Scores[3] != 0 || len(g.hands[0]) != 0 || len(g.hands[2]) != 0 || !strings.Contains(g.message, "玩家 4") {
		t.Fatalf("bad final ranks %+v %q", p, g.message)
	}
}

func TestGoFishCollectsBooksAndRefillsEmptyHands(t *testing.T) {
	p := cardPos(2)
	g := &cardParty{game: "gofish", hands: [][]int{{2, 15, 28}, {41}}, stock: []int{17, 4}, books: make([][]int, 2)}
	if msg := g.act(&p, 1, cardMove("ask", 2, 8)); msg == "" || len(g.stock) != 2 {
		t.Fatal("asked for an unheld rank")
	}
	if msg := g.act(&p, 1, cardMove("ask", 2, 2)); msg != "" {
		t.Fatal(msg)
	}
	if p.Scores[0] != 1 || p.Turn != 1 || len(g.stock) != 0 || !slices.Equal(g.books[0], []int{2}) || len(g.hands[0]) != 1 || len(g.hands[1]) != 1 {
		t.Fatalf("book/refill failed: %+v %+v", g, p)
	}
	if msg := g.act(&p, 1, cardMove("ask", 2, 4)); msg != "" {
		t.Fatal(msg)
	}
}

func TestGoFishLastBookAndDryRound(t *testing.T) {
	p := cardPos(2)
	g := &cardParty{game: "gofish", hands: [][]int{{2, 15, 28}, {41}}, books: make([][]int, 2)}
	if msg := g.act(&p, 1, cardMove("ask", 2, 2)); msg != "" || p.Winner != 1 {
		t.Fatalf("last book: %+v %q", p, msg)
	}
	p = cardPos(3)
	g = &cardParty{game: "gofish", hands: [][]int{{0}, {1}, {2}}, books: make([][]int, 3)}
	for i := 0; i < 3; i++ {
		if msg := g.act(&p, i+1, cardMove("ask", (i+1)%3+1, i)); msg != "" {
			t.Fatal(msg)
		}
	}
	if p.Status != "draw" {
		t.Fatalf("dry deck stuck: %+v", p)
	}
}
