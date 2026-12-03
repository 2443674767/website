package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

// Cards 0–51 are arranged in four thirteen-card suits. Card 52 is the joker.
const partyJoker = 52

var partyCardRanks = [...]string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}
var partyCardSuits = [...]string{"黑桃", "红桃", "方块", "梅花"}

type cardParty struct {
	game      string
	hands     [][]int
	stock     []int
	top, suit int
	books     [][]int
	passes    int
	message   string
}

type cardPartyView struct {
	Hand    []int   `json:"hand"`
	Counts  []int   `json:"counts"`
	Stock   int     `json:"stock"`
	Top     *int    `json:"top,omitempty"`
	Suit    *int    `json:"suit,omitempty"`
	Books   [][]int `json:"books,omitempty"`
	Message string  `json:"message"`
}

func shufflePartyCards(cards []int) {
	rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
}

func newCardParty(game string, players int, pos *arcadePosition) partyModule {
	size := 52
	if game == "oldmaid" {
		size++
	}
	g := &cardParty{game: game, hands: make([][]int, players), stock: make([]int, size)}
	for i := range g.stock {
		g.stock[i] = i
	}
	shufflePartyCards(g.stock)
	if game == "oldmaid" {
		g.dealMaid(pos)
		return g
	}
	deal := 5
	if players == 2 || (game == "gofish" && players == 3) {
		deal = 7
	}
	for range deal {
		for seat := range players {
			g.draw(seat)
		}
	}
	if game == "crazy8" {
		// The opening discard must specify a suit without a player's choice.
		i := slices.IndexFunc(g.stock, func(c int) bool { return c%13 != 7 })
		g.top = g.stock[i]
		g.suit = g.top / 13
		g.stock = slices.Delete(g.stock, i, i+1)
		g.message = "底牌已翻开，可以接同花色、同点数或任意一张 8。"
	}
	return g
}

func (g *cardParty) draw(seat int) int {
	last := len(g.stock) - 1
	c := g.stock[last]
	g.stock = g.stock[:last]
	g.hands[seat] = append(g.hands[seat], c)
	return c
}

func (g *cardParty) snapshot(side int) any {
	v := cardPartyView{Counts: make([]int, len(g.hands)), Hand: []int{}, Stock: len(g.stock), Message: g.message}
	for i, h := range g.hands {
		v.Counts[i] = len(h)
	}
	if side >= 1 && side <= len(g.hands) {
		v.Hand = append(v.Hand, g.hands[side-1]...)
		slices.Sort(v.Hand)
	}
	if g.game == "crazy8" {
		top, suit := g.top, g.suit
		v.Top, v.Suit = &top, &suit
	}
	if g.game == "gofish" {
		v.Books = make([][]int, len(g.books))
		for i, b := range g.books {
			v.Books[i] = slices.Clone(b)
		}
	}
	return v
}

func (g *cardParty) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if pos.Status != "playing" || side != pos.Turn || side < 1 || side > len(g.hands) {
		return "请等待你的回合"
	}
	switch g.game {
	case "crazy8":
		return g.crazyMove(pos, side, req)
	case "oldmaid":
		return g.maidMove(pos, side, req)
	default:
		return "未知纸牌游戏"
	}
}

func (g *cardParty) canPlay(c int) bool {
	return c%13 == 7 || c%13 == g.top%13 || c/13 == g.suit
}

func (g *cardParty) crazyMove(pos *arcadePosition, side int, req arcadeRequest) string {
	seat := side - 1
	hand := g.hands[seat]
	switch req.Choice {
	case "play":
		if req.X == nil {
			return "请选择要出的牌"
		}
		c := *req.X
		i := slices.Index(hand, c)
		if i < 0 || !g.canPlay(c) {
			return "请出同花色、同点数或一张 8"
		}
		suit := c / 13
		if c%13 == 7 {
			if req.Y == nil || *req.Y < 0 || *req.Y > 3 {
				return "打出 8 时请选择接下来的花色"
			}
			suit = *req.Y
		}
		g.top, g.suit, g.passes = c, suit, 0
		g.hands[seat] = slices.Delete(hand, i, i+1)
		g.message = fmt.Sprintf("玩家 %d 打出了%s %s。", side, partyCardSuits[c/13], partyCardRanks[c%13])
		if c%13 == 7 {
			g.message += "下家接" + partyCardSuits[suit] + "。"
		}
		if len(g.hands[seat]) == 0 {
			pos.Scores[seat] = 1
			pos.finish(side)
			return ""
		}
	case "draw":
		if slices.ContainsFunc(hand, g.canPlay) {
			return "你手里有可以接的牌，请出牌"
		}
		if len(g.stock) > 0 {
			g.draw(seat)
			g.passes = 0
			g.message = fmt.Sprintf("玩家 %d 摸了一张牌。", side)
		} else {
			g.passes++
			g.message = fmt.Sprintf("玩家 %d 无牌可接，跳过回合。", side)
			if g.passes == len(g.hands) {
				g.finishBlockedEights(pos)
				return ""
			}
		}
	default:
		return "请选择出牌或摸牌"
	}
	pos.Turn = partyNext(side, len(g.hands))
	return ""
}

func (g *cardParty) finishBlockedEights(pos *arcadePosition) {
	penalties := make([]int, len(g.hands))
	for i, hand := range g.hands {
		for _, c := range hand {
			value := min(c%13+1, 10)
			if c%13 == 7 {
				value = 50
			}
			penalties[i] += value
		}
	}
	lowest := slices.Min(penalties)
	for i, p := range penalties {
		if p == lowest {
			pos.Scores[i] = 1
		}
	}
	g.message = fmt.Sprintf("所有人都无法接牌。剩余手牌点数最低为 %d 点。", lowest)
	partyFinishScores(pos)
}

func (g *cardParty) nextActive(side int) int {
	for range g.hands {
		side = partyNext(side, len(g.hands))
		if len(g.hands[side-1]) > 0 {
			return side
		}
	}
	return 0
}

// A lone joker never makes a pair, even with an ace.
func (g *cardParty) addMaidCard(seat, c int) bool {
	hand := g.hands[seat]
	if c != partyJoker {
		i := slices.IndexFunc(hand, func(other int) bool { return other != partyJoker && other%13 == c%13 })
		if i >= 0 {
			g.hands[seat] = slices.Delete(hand, i, i+1)
			return true
		}
	}
	g.hands[seat] = append(hand, c)
	return false
}

func (g *cardParty) dealMaid(pos *arcadePosition) {
	for {
		clear(g.hands)
		for i, card := range g.stock {
			g.addMaidCard(i%len(g.hands), card)
		}
		active := 0
		for _, hand := range g.hands {
			shufflePartyCards(hand)
			if len(hand) > 0 {
				active++
			}
		}
		if active > 1 {
			break
		}
		// Every opening pair cancelled. Redeal so everyone gets an actual game.
		shufflePartyCards(g.stock)
	}
	g.stock = nil
	g.message = "起手对子已移出，每次从下家抽一张。"
	g.rankMaid(pos)
	if len(g.hands[0]) == 0 {
		pos.Turn = g.nextActive(1)
	}
}

func (g *cardParty) rankMaid(pos *arcadePosition) {
	remaining := len(g.hands)
	for _, score := range pos.Scores {
		if score > 0 {
			remaining--
		}
	}
	active, last := 0, 0
	for seat, hand := range g.hands {
		if len(hand) > 0 {
			active++
			last = seat + 1
		} else if pos.Scores[seat] == 0 {
			pos.Scores[seat] = remaining
		}
	}
	if active == 1 {
		g.message = fmt.Sprintf("玩家 %d 留下了鬼牌。先出完手牌的玩家排名靠前。", last)
		partyFinishScores(pos)
	}
}

func (g *cardParty) maidMove(pos *arcadePosition, side int, req arcadeRequest) string {
	target := g.nextActive(side)
	if target == side || target == 0 || req.Choice != "take" || req.X == nil || *req.X < 0 || *req.X >= len(g.hands[target-1]) {
		return "请选择下家的一张牌背"
	}
	slot := *req.X
	hand := g.hands[target-1]
	c := hand[slot]
	g.hands[target-1] = slices.Delete(hand, slot, slot+1)
	paired := g.addMaidCard(side-1, c)
	shufflePartyCards(g.hands[side-1])
	g.message = fmt.Sprintf("玩家 %d 从玩家 %d 处抽了一张牌。", side, target)
	if paired {
		g.message += "凑成一对 " + partyCardRanks[c%13] + "。"
	}
	g.rankMaid(pos)
	if pos.Status == "playing" {
		pos.Turn = g.nextActive(side)
	}
	return ""
}
