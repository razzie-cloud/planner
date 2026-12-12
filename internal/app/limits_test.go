package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/store"
)

func TestBoardCapacitySerializesCreates(t *testing.T) {
	s := testStorageWithLimits(t, store.Limits{MaxBoards: 2, MaxCardsPerBoard: 2})
	owner := uuid.New()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := range 8 {
		wg.Go(func() {
			_, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), fmt.Sprintf("Board %d", i), "simple")
			results <- err
		})
	}
	wg.Wait()
	close(results)
	wins, limits := 0, 0
	for err := range results {
		switch err {
		case nil:
			wins++
		case store.ErrLimit:
			limits++
		default:
			t.Fatal(err)
		}
	}
	if wins != 2 || limits != 6 {
		t.Fatal("concurrent capacity", wins, limits)
	}
	boards, _, err := s.Boards(t.Context(), owner, 0)
	if err != nil || len(boards) != 2 {
		t.Fatal(boards, err)
	}
	b := boards[0]
	if retry, err := s.CreateBoard(t.Context(), owner, b.ID, b.Name, "simple"); err != nil || retry.ID != b.ID {
		t.Fatal("retry at capacity", err)
	}
	if _, err := s.CreateBoard(t.Context(), owner, b.ID, "Changed retry", "simple"); err != store.ErrConflict {
		t.Fatal("conflicting retry", err)
	}
	if _, err := s.CreateBoard(t.Context(), uuid.New(), uuid.NewString(), "Other owner", "simple"); err != nil {
		t.Fatal("owner isolation", err)
	}
	if err := s.DeleteBoard(t.Context(), owner, b.ID, b.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Replacement", "simple"); err != nil {
		t.Fatal("deletion must free capacity", err)
	}
}

func TestCardCapacitySerializesCreates(t *testing.T) {
	s := testStorageWithLimits(t, store.Limits{MaxBoards: 2, MaxCardsPerBoard: 1})
	owner := uuid.New()
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Board", "simple")
	if err != nil {
		t.Fatal(err)
	}
	changes := []store.Change{
		{Kind: "create_card", ID: uuid.NewString(), Title: "One", Color: "Gold", ColumnID: b.ColumnIDs[0], Revision: b.Revision},
		{Kind: "create_card", ID: uuid.NewString(), Title: "Two", Color: "Gold", ColumnID: b.ColumnIDs[1], Revision: b.Revision},
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, c := range changes {
		wg.Go(func() { _, err := s.Change(t.Context(), owner, b.ID, c); results <- err })
	}
	wg.Wait()
	close(results)
	wins, conflicts := 0, 0
	for err := range results {
		switch err {
		case nil:
			wins++
		case store.ErrConflict:
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal(wins, conflicts)
	}
	b, err = s.Board(t.Context(), owner, b.ID)
	if err != nil || len(b.Cards) != 1 {
		t.Fatal(b, err)
	}
	var rejected store.Change
	for _, c := range changes {
		if c.ID == b.Cards[0].ID {
			if _, err := s.Change(t.Context(), owner, b.ID, c); err != nil {
				t.Fatal("retry at capacity", err)
			}
		} else {
			rejected = c
			rejected.Revision = b.Revision
			if _, err := s.Change(t.Context(), owner, b.ID, rejected); err != store.ErrLimit {
				t.Fatal("limit after conflict reload", err)
			}
		}
	}
	b, err = s.Change(t.Context(), owner, b.ID, store.Change{Kind: "delete_card", ID: b.Cards[0].ID, Revision: b.Revision})
	if err != nil {
		t.Fatal(err)
	}
	rejected.Revision = b.Revision
	if _, err := s.Change(t.Context(), owner, b.ID, rejected); err != nil {
		t.Fatal("deletion must free capacity", err)
	}
}

func TestCapacityErrorsAreLocalized(t *testing.T) {
	s := testStorageWithLimits(t, store.Limits{MaxBoards: 1, MaxCardsPerBoard: 1})
	owner := uuid.New()
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Board", "simple")
	if err != nil {
		t.Fatal(err)
	}
	b, err = s.Change(t.Context(), owner, b.ID, store.Change{Kind: "create_card", ID: uuid.NewString(), Title: "First", Color: "Slate", ColumnID: b.ColumnIDs[0], Revision: b.Revision})
	if err != nil {
		t.Fatal(err)
	}
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"en", "hu"} {
		for _, tc := range []struct {
			path string
			body any
		}{
			{"/api/boards", map[string]string{"id": uuid.NewString(), "name": "Extra", "type_id": "simple"}},
			{"/api/boards/" + b.ID, store.Change{Kind: "create_card", ID: uuid.NewString(), Title: "Extra", Color: "Slate", ColumnID: b.ColumnIDs[1], Revision: b.Revision}},
		} {
			body, _ := json.Marshal(tc.body)
			r := httptest.NewRequest("POST", testOrigin+tc.path, strings.NewReader(string(body)))
			r.Header.Set("Origin", testOrigin)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept-Language", language)
			signer.sign(r, testOrigin, owner)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			want := "capacity"
			if language == "hu" {
				want = "megengedett"
			}
			if w.Code != 422 || !strings.Contains(w.Body.String(), want) {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
}
