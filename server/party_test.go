package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPartyRoomsSupportEveryTableSize(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	for game := range partyFactories {
		for n := 2; n <= 6; n++ {
			t.Run(fmt.Sprintf("%s/%d", game, n), func(t *testing.T) {
				host := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":%q}`, game)
				tokens := []string{host.Token}
				for len(tokens) < n {
					guest := gameCall(t, h, arcadeURL, 200, gomokuJoin, host.Room)
					if guest.Side != len(tokens)+1 || guest.Status != "waiting" {
						t.Fatalf("unexpected guest seat or premature start: %+v", guest)
					}
					tokens = append(tokens, guest.Token)
				}
				if n == 6 {
					gameCall(t, h, arcadeURL, 409, gomokuJoin, host.Room)
				}
				gameCall(t, h, arcadeURL, 403, `{"action":"start","room":%q,"token":%q}`, host.Room, tokens[1])
				gameCall(t, h, arcadeURL, 200, `{"action":"start","room":%q,"token":%q}`, host.Room, host.Token)
				gameCall(t, h, arcadeURL, 409, gomokuJoin, host.Room)
				for seat, token := range tokens {
					req := httptest.NewRequest("POST", arcadeURL, strings.NewReader(fmt.Sprintf(gomokuState, host.Room, token)))
					req.Header.Set("Content-Type", "application/json")
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, req)
					var view arcadeResponse
					if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil || rec.Code != 200 {
						t.Fatalf("seat %d state: %v, %d", seat+1, err, rec.Code)
					}
					if view.Game != game || view.Status != "playing" || view.Side != seat+1 ||
						view.Players != n || len(view.Detail) == 0 || len(view.Scores) != n {
						t.Fatalf("seat %d did not receive its started game", seat+1)
					}
				}
			})
		}
	}
}

func TestPartyStaleActionKeepsNewerBoard(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	room := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":"nim"}`)
	guest := gameCall(t, h, arcadeURL, 200, gomokuJoin, room.Room)
	gameCall(t, h, arcadeURL, 200, `{"action":"start","room":%q,"token":%q}`, room.Room, room.Token)
	move := `{"action":"move","room":%q,"token":%q,"choice":"take","x":1,"y":1,"revision":%d}`
	gameCall(t, h, arcadeURL, 200, move, room.Room, room.Token, 1)
	gameCall(t, h, arcadeURL, 409, move, room.Room, guest.Token, 1)
	gameCall(t, h, arcadeURL, 200, move, room.Room, guest.Token, 2)
}
