package app

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/store"
)

func TestColorNamesAPIAndBoardScope(t *testing.T) {
	s := testStorage(t)
	owner, other := uuid.New(), uuid.New()
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Board", "simple")
	if err != nil {
		t.Fatal(err)
	}
	sibling, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Same type", "simple")
	if err != nil {
		t.Fatal(err)
	}
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		who    uuid.UUID
		origin string
		signed bool
		body   string
		want   int
	}{
		{"unsigned", owner, testOrigin, false, `{"kind":"color_names","revision":1,"color_names":{"Gold":"Priority"}}`, 401},
		{"origin", owner, "https://other.example", true, `{"kind":"color_names","revision":1,"color_names":{"Gold":"Priority"}}`, 403},
		{"other owner", other, testOrigin, true, `{"kind":"color_names","revision":1,"color_names":{"Gold":"Priority"}}`, 404},
		{"unknown color", owner, testOrigin, true, `{"kind":"color_names","revision":1,"color_names":{"Magenta":"Priority"}}`, 422},
		{"wrong type", owner, testOrigin, true, `{"kind":"color_names","revision":1,"color_names":{"Gold":12}}`, 422},
		{"save", owner, testOrigin, true, `{"kind":"color_names","revision":1,"color_names":{"Gold":"  Urgent <work> \"now\"  ","Blue":"Your boards"}}`, 200},
		{"stale", owner, testOrigin, true, `{"kind":"color_names","revision":1,"color_names":{}}`, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", testOrigin+"/api/boards/"+b.ID, strings.NewReader(tc.body))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", "application/json")
			if tc.signed {
				signer.sign(r, testOrigin, tc.who)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	loaded, err := s.Board(t.Context(), owner, b.ID)
	if err != nil || loaded.Revision != 2 || loaded.ColorNames["Gold"] != `Urgent <work> "now"` || loaded.ColorNames["Blue"] != "Your boards" {
		t.Fatal(loaded, err)
	}
	loaded, err = s.Change(t.Context(), owner, b.ID, store.Change{Kind: "create_card", Revision: loaded.Revision, ID: uuid.NewString(), Title: "Card", Color: "Gold", ColumnID: loaded.ColumnIDs[0]})
	if err != nil || loaded.ColorNames["Blue"] != "Your boards" || loaded.Cards[0].Color != "Gold" {
		t.Fatal("ordinary edits must preserve labels and machine colors", loaded, err)
	}
	loaded, err = s.Board(t.Context(), owner, b.ID)
	if err != nil || loaded.ColorNames["Blue"] != "Your boards" {
		t.Fatal("durability", loaded, err)
	}
	sibling, err = s.Board(t.Context(), owner, sibling.ID)
	if err != nil || len(sibling.ColorNames) != 0 {
		t.Fatal("names leaked to sibling board", sibling, err)
	}
	types, err := s.Types(t.Context(), owner)
	if err != nil || len(types) != 3 || types[0].Name != "Simple" {
		t.Fatal("types changed", types, err)
	}
	// Clear labels through the public mutation contract.
	body, _ := json.Marshal(store.Change{Kind: "color_names", Revision: loaded.Revision, ColorNames: map[string]string{}})
	r := httptest.NewRequest("POST", testOrigin+"/api/boards/"+b.ID, strings.NewReader(string(body)))
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json")
	signer.sign(r, testOrigin, owner)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	loaded, err = s.Board(t.Context(), owner, b.ID)
	if err != nil || len(loaded.ColorNames) != 0 || len(loaded.Cards) != 1 {
		t.Fatal("clear must retain cards", loaded, err)
	}
}
