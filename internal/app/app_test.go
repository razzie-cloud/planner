package app

import (
	"aidanwoods.dev/go-paseto"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/db"
	"github.com/razzie-cloud/planner/internal/gatewayidentity"
	"github.com/razzie-cloud/planner/internal/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const testOrigin = "https://planner.example"
const testIssuer = "https://auth.example"

type testSigner struct {
	key      paseto.V4AsymmetricSecretKey
	id       string
	now      time.Time
	verifier *gatewayidentity.Verifier
}

func newTestSigner(t *testing.T, audience string) testSigner {
	t.Helper()
	s := testSigner{key: paseto.NewV4AsymmetricSecretKey(), now: time.Now().UTC().Truncate(time.Second)}
	id := sha256.Sum256(s.key.Public().ExportBytes())
	s.id = hex.EncodeToString(id[:16])
	discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": testIssuer, "expires_at": s.now.Add(5 * time.Minute),
			"keys": []map[string]any{{
				"kid": s.id, "public_key": s.key.Public().ExportHex(),
				"not_before": s.now.Add(-time.Minute), "expires_at": s.now.Add(time.Hour),
			}},
		})
	}))
	t.Cleanup(discovery.Close)
	var err error
	s.verifier, err = gatewayidentity.New(t.Context(), discovery.URL, audience)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (s testSigner) sign(r *http.Request, audience string, owner uuid.UUID) {
	token := paseto.NewToken()
	token.SetIssuer(testIssuer)
	token.SetAudience(audience)
	token.SetSubject(owner.String())
	token.SetIssuedAt(s.now)
	token.SetNotBefore(s.now)
	token.SetExpiration(s.now.Add(time.Minute))
	token.SetString("name", "Alice")
	token.SetString("method", r.Method)
	token.SetString("uri", r.URL.RequestURI())
	_ = token.Set("admin", false)
	token.SetFooter([]byte(s.id))
	r.Header.Set(gatewayidentity.Header, token.V4Sign(s.key, nil))
	r.Header.Set("X-Auth-Request-User", owner.String())
	r.Header.Set("X-Auth-Request-Name", "Alice")
}

func testStorage(t *testing.T) *store.Store {
	return testStorageWithLimits(t, store.Limits{MaxBoards: 256, MaxCardsPerBoard: 1024})
}

func testStorageWithLimits(t *testing.T, limits store.Limits) *store.Store {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set disposable loopback TEST_DATABASE_URL")
	}
	u, e := url.Parse(raw)
	if e != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") {
		t.Fatal("integration database must be loopback")
	}
	admin, e := sql.Open("pgx", raw)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "planner_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	database, e := sql.Open("pgx", u.String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { database.Close() })
	database.SetMaxOpenConns(4)
	if e = db.Migrate(t.Context(), database); e != nil {
		t.Fatal(e)
	}
	return store.New(database, limits)
}
func TestProtectedBoundaries(t *testing.T) {
	signer := newTestSigner(t, testOrigin)
	handler, e := New(config.Config{Origin: testOrigin}, nil, signer.verifier, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		method, path, origin, body string
		signed                     bool
		want                       int
	}{
		{"GET", "/static/planner.js", "", "", false, 200}, {"GET", "/static/", "", "", false, 404}, {"POST", "/static/planner.js", testOrigin, "{}", false, 405},
		{"GET", "/boards", "", "", false, 401}, {"GET", "/healthz", "", "", true, 404}, {"GET", "http://127.0.0.1:8080/healthz", "", "", false, 200}, {"GET", "https://other.example/static/planner.js", "", "", false, 404},
		{"POST", "/api/boards", "https://other.example", "{}", true, 403}, {"POST", "/api/boards", testOrigin, `{"name":"x","unexpected":true}`, true, 422}, {"POST", "/api/boards", testOrigin, strings.Repeat("x", 70000), true, 422},
	} {
		t.Run(fmt.Sprint(tc.method, tc.path, tc.want), func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if strings.HasPrefix(tc.path, "/") {
				r.URL.Scheme = "https"
				r.URL.Host = "planner.example"
				r.Host = "planner.example"
			}
			r.Header.Set("Content-Type", "application/json")
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			r.Header.Set("X-Auth-Request-User", uuid.NewString())
			r.Header.Set("X-Auth-Request-Name", "spoofed")
			if tc.signed {
				signer.sign(r, testOrigin, uuid.New())
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
func TestDurabilityOwnershipAndConcurrentMoves(t *testing.T) {
	s := testStorage(t)
	ctx := t.Context()
	owner, other := uuid.New(), uuid.New()
	typ := store.Type{ID: uuid.NewString(), Name: "Custom", Description: "**Markdown**", Columns: []string{"Inbox", "Working", "Done", "Later"}}
	if e := s.CreateType(ctx, owner, typ); e != nil {
		t.Fatal(e)
	}
	if e := s.CreateType(ctx, owner, typ); e != nil {
		t.Fatal("type retry", e)
	}
	types, e := s.Types(ctx, other)
	if e != nil || len(types) != 3 {
		t.Fatal("cross-owner type", types, e)
	}
	b, e := s.CreateBoard(ctx, owner, uuid.NewString(), "Plan", typ.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Board(ctx, other, b.ID); e != sql.ErrNoRows {
		t.Fatal("cross-owner board", e)
	}
	cardID := uuid.NewString()
	create := store.Change{Kind: "create_card", Revision: b.Revision, ID: cardID, Title: "One", Description: "**Details**", Color: "Gold", ColumnID: b.ColumnIDs[0]}
	b, e = s.Change(ctx, owner, b.ID, create)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.Change(ctx, owner, b.ID, create)
	if e != nil || len(again.Cards) != 1 {
		t.Fatal("create retry", e)
	}
	if _, e = s.Change(ctx, other, b.ID, store.Change{Kind: "color", Revision: b.Revision, ID: cardID, Color: "Blue"}); e != sql.ErrNoRows {
		t.Fatal("cross-owner mutation", e)
	}
	original := b
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, c := range []store.Change{{Kind: "move_card", Revision: b.Revision, ID: cardID, ColumnID: b.ColumnIDs[1]}, {Kind: "color", Revision: b.Revision, ID: cardID, Color: "Violet"}} {
		wg.Go(func() { _, e := s.Change(ctx, owner, original.ID, c); results <- e })
	}
	wg.Wait()
	close(results)
	wins, conflicts := 0, 0
	for e := range results {
		if e == nil {
			wins++
		} else if e == store.ErrConflict {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("lost-update protection", wins, conflicts)
	}
	b, e = s.Board(ctx, owner, b.ID)
	if e != nil {
		t.Fatal(e)
	}
	columnID := b.ColumnIDs[b.Cards[0].Column]
	b, e = s.Change(ctx, owner, b.ID, store.Change{Kind: "move_column", Revision: b.Revision, ColumnID: columnID})
	if e != nil {
		t.Fatal(e)
	}
	if b.ColumnIDs[b.Cards[0].Column] != columnID || b.Cards[0].Column != 3 {
		t.Fatal("column move detached card")
	}
	loaded, e := s.Board(ctx, owner, b.ID)
	if e != nil || loaded.Revision != b.Revision || loaded.Cards[0].Description != "**Details**" {
		t.Fatal("durable load", e)
	}
	handler, e := New(config.Config{Origin: testOrigin, LandingOrigin: "https://home.example"}, s, newTestSigner(t, testOrigin).verifier, nil)
	if e != nil || handler == nil {
		t.Fatal(e)
	}
}

func TestBoardDeletionAndColorPreview(t *testing.T) {
	s := testStorage(t)
	owner, other := uuid.New(), uuid.New()
	board, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Delete me", "simple")
	if err != nil {
		t.Fatal(err)
	}
	board, err = s.Change(t.Context(), owner, board.ID, store.Change{Kind: "create_card", Revision: board.Revision, ID: uuid.NewString(), Title: "A card", Description: "Private description", Color: "Teal", ColumnID: board.ColumnIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	boards, _, err := s.Boards(t.Context(), owner, 0)
	if err != nil || len(boards) != 1 || len(boards[0].Cards) != 1 {
		t.Fatal("overview", boards, err)
	}
	preview := boards[0].Cards[0]
	if preview.Color != "Teal" || preview.Column != 0 || preview.Description != "" || preview.Title != "" {
		t.Fatal("overview must include color counts without descriptions/titles", preview)
	}
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, origin, body string
		owner              uuid.UUID
		signed             bool
		want               int
	}{
		{"unsigned", testOrigin, `{"revision":2}`, owner, false, 401},
		{"wrong origin", "https://other.example", `{"revision":2}`, owner, true, 403},
		{"other owner", testOrigin, `{"revision":2}`, other, true, 404},
		{"missing revision", testOrigin, `{}`, owner, true, 422},
		{"unknown field", testOrigin, `{"revision":2,"extra":true}`, owner, true, 422},
		{"stale revision", testOrigin, `{"revision":1}`, owner, true, 409},
		{"delete", testOrigin, `{"revision":2}`, owner, true, 200},
		{"already deleted", testOrigin, `{"revision":2}`, owner, true, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", testOrigin+"/api/boards/"+board.ID+"/delete", strings.NewReader(tc.body))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", "application/json")
			if tc.signed {
				signer.sign(r, testOrigin, tc.owner)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			_, err := s.Board(t.Context(), owner, board.ID)
			if tc.want == 200 || tc.name == "already deleted" {
				if err != sql.ErrNoRows {
					t.Fatal("board survived deletion", err)
				}
			} else if err != nil {
				t.Fatal("failed deletion removed board", err)
			}
		})
	}
	boards, _, err = s.Boards(t.Context(), owner, 0)
	if err != nil || len(boards) != 0 {
		t.Fatal("deleted board in overview", boards, err)
	}
}

func TestDeleteSerializesWithChanges(t *testing.T) {
	s := testStorage(t)
	owner := uuid.New()
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Race", "simple")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var deleted, changed error
	wg.Go(func() { deleted = s.DeleteBoard(t.Context(), owner, b.ID, b.Revision) })
	wg.Go(func() {
		_, changed = s.Change(t.Context(), owner, b.ID, store.Change{Kind: "create_card", Revision: b.Revision, ID: uuid.NewString(), Title: "Concurrent card", Color: "Cyan", ColumnID: b.ColumnIDs[0]})
	})
	wg.Wait()
	loaded, err := s.Board(t.Context(), owner, b.ID)
	if deleted == nil {
		if changed != sql.ErrNoRows || err != sql.ErrNoRows {
			t.Fatal("deleted board resurrected", changed, err)
		}
	} else if deleted != store.ErrConflict || changed != nil || err != nil || len(loaded.Cards) != 1 {
		t.Fatal("concurrent edit must prevent stale deletion", deleted, changed, err)
	}
}

func TestSidebarBoards(t *testing.T) {
	s := testStorage(t)
	owner := uuid.New()
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	getSidebar := func(path string, fragment bool) string {
		t.Helper()
		r := httptest.NewRequest("GET", testOrigin+path, nil)
		if fragment {
			r.Header.Set("HX-Request", "true")
		}
		signer.sign(r, testOrigin, owner)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: status %d", path, w.Code)
		}
		_, sidebar, ok := strings.Cut(w.Body.String(), `<aside class="sidebar">`)
		if !ok {
			t.Fatal("missing sidebar")
		}
		sidebar, _, _ = strings.Cut(sidebar, "</aside>")
		return sidebar
	}
	if strings.Contains(getSidebar("/boards", false), `class="board-links"`) {
		t.Fatal("empty sidebar has board links")
	}
	var boards []store.Board
	for i := 0; i < store.PageSize+1; i++ {
		b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), fmt.Sprintf("Board <%d>", i), "simple")
		if err != nil {
			t.Fatal(err)
		}
		boards = append(boards, b)
	}
	other, err := s.CreateBoard(t.Context(), uuid.New(), uuid.NewString(), "Private board", "simple")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Change(t.Context(), owner, boards[0].ID, store.Change{Kind: "rename_board", Revision: boards[0].Revision, Name: boards[0].Name}); err != nil {
		t.Fatal(err)
	}
	firstPage, more, err := s.Boards(t.Context(), owner, 0)
	if err != nil || !more || len(firstPage) != store.PageSize || firstPage[0].ID != boards[0].ID {
		t.Fatal("activity must move an old board onto the first page", firstPage, more, err)
	}
	secondPage, more, err := s.Boards(t.Context(), owner, 1)
	if err != nil || more || len(secondPage) != 1 || secondPage[0].ID != boards[1].ID {
		t.Fatal("activity pagination lost or duplicated a board", secondPage, more, err)
	}
	for _, path := range []string{"/boards", "/boards?page=1", "/types", "/boards/" + boards[0].ID} {
		for _, fragment := range []bool{false, true} {
			sidebar := getSidebar(path, fragment)
			if strings.Index(sidebar, boards[0].ID) > strings.Index(sidebar, boards[len(boards)-1].ID) {
				t.Fatal("sidebar must put the most recently changed board first")
			}
			if strings.Contains(sidebar, other.ID) || strings.Contains(sidebar, other.Name) {
				t.Fatal("sidebar exposes another owner's board")
			}
			for i, b := range boards {
				if strings.Count(sidebar, `href="/boards/`+b.ID+`"`) != 1 || !strings.Contains(sidebar, fmt.Sprintf("Board &lt;%d&gt;", i)) {
					t.Fatalf("%s: missing or duplicate board %d", path, i)
				}
			}
			current := strings.Count(sidebar, `aria-current="page"`)
			if current != 1 {
				t.Fatalf("%s: expected one current navigation link, got %d", path, current)
			}
			if strings.HasPrefix(path, "/boards/") && !strings.Contains(sidebar, `hx-get="`+path+`" hx-target="#planner-app" hx-swap="outerHTML" aria-current="page"`) {
				t.Fatal("selected board is not marked current")
			}
		}
	}
}

func TestBoardsByLastActivity(t *testing.T) {
	s := testStorage(t)
	ctx := t.Context()
	owner := uuid.New()
	older, err := s.CreateBoard(ctx, owner, uuid.NewString(), "Older", "simple")
	if err != nil {
		t.Fatal(err)
	}
	newer, err := s.CreateBoard(ctx, owner, uuid.NewString(), "Newer", "simple")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateBoard(ctx, uuid.New(), uuid.NewString(), "Other owner", "simple"); err != nil {
		t.Fatal(err)
	}
	checkOrder := func(first, second string) {
		t.Helper()
		boards, more, err := s.Boards(ctx, owner, 0)
		if err != nil || more || len(boards) != 2 || boards[0].ID != first || boards[1].ID != second {
			t.Fatal("unexpected overview order", boards, more, err)
		}
		links, err := s.BoardLinks(ctx, owner)
		if err != nil || len(links) != 2 || links[0].ID != first || links[1].ID != second {
			t.Fatal("unexpected sidebar order", links, err)
		}
	}
	checkOrder(newer.ID, older.ID)
	cardID := uuid.NewString()
	createCard := store.Change{Kind: "create_card", ID: cardID, Title: "Task", Color: "Slate", ColumnID: older.ColumnIDs[0]}
	for _, change := range []store.Change{
		createCard,
		{Kind: "edit_card", ID: cardID, Title: "Edited task", Color: "Slate"},
		{Kind: "color", ID: cardID, Color: "Gold"},
		{Kind: "color_names", ColorNames: map[string]string{"Gold": "Priority"}},
		{Kind: "move_card", ID: cardID, ColumnID: older.ColumnIDs[1]},
		{Kind: "move_column", ColumnID: older.ColumnIDs[0]},
		{Kind: "rename_board", Name: "Renamed"},
		{Kind: "delete_card", ID: cardID},
	} {
		t.Run(change.Kind, func(t *testing.T) {
			newer, err = s.Change(ctx, owner, newer.ID, store.Change{Kind: "rename_board", Revision: newer.Revision, Name: newer.Name})
			if err != nil {
				t.Fatal(err)
			}
			checkOrder(newer.ID, older.ID)
			if change.Kind == "edit_card" {
				retry := createCard
				retry.Revision = 1
				if _, err := s.Change(ctx, owner, older.ID, retry); err != nil {
					t.Fatal(err)
				}
				checkOrder(newer.ID, older.ID)
			}
			change.Revision = older.Revision
			older, err = s.Change(ctx, owner, older.ID, change)
			if err != nil {
				t.Fatal(err)
			}
			checkOrder(older.ID, newer.ID)
			if _, err := s.Board(ctx, owner, newer.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := s.CreateBoard(ctx, owner, newer.ID, newer.Name, "simple"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Change(ctx, owner, newer.ID, store.Change{Kind: "rename_board", Revision: newer.Revision - 1, Name: "Stale"}); err != store.ErrConflict {
				t.Fatal(err)
			}
			if _, err := s.Change(ctx, owner, newer.ID, store.Change{Kind: "rename_board", Revision: newer.Revision, Name: " "}); err != store.ErrInvalid {
				t.Fatal(err)
			}
			checkOrder(older.ID, newer.ID)
		})
	}
}

func TestPinnedBoardsKeepActivityOrder(t *testing.T) {
	s := testStorage(t)
	ctx := t.Context()
	owner := uuid.New()
	boards := make([]store.Board, store.PageSize+2)
	for i := range boards {
		var err error
		boards[i], err = s.CreateBoard(ctx, owner, uuid.NewString(), fmt.Sprintf("Board %d", i), "simple")
		if err != nil {
			t.Fatal(err)
		}
	}
	change := func(i int, c store.Change) {
		t.Helper()
		c.Revision = boards[i].Revision
		var err error
		boards[i], err = s.Change(ctx, owner, boards[i].ID, c)
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(first ...int) {
		t.Helper()
		page, more, err := s.Boards(ctx, owner, 0)
		if err != nil || !more || len(page) != store.PageSize {
			t.Fatal(page, more, err)
		}
		for i, want := range first {
			if page[i].ID != boards[want].ID {
				t.Fatalf("position %d: got %s, want %s", i, page[i].Name, boards[want].Name)
			}
		}
		last, more, err := s.Boards(ctx, owner, 1)
		if err != nil || more || len(last) != 2 {
			t.Fatal(last, more, err)
		}
		seen := map[string]bool{}
		for _, b := range append(page, last...) {
			if seen[b.ID] {
				t.Fatal("duplicate across pages", b.ID)
			}
			seen[b.ID] = true
		}
	}
	// Pin the two oldest boards in reverse activity order, across the page boundary.
	change(1, store.Change{Kind: "pin_board", Pinned: true})
	change(0, store.Change{Kind: "pin_board", Pinned: true})
	check(1, 0, 51, 50)
	loaded, err := s.Board(ctx, owner, boards[0].ID)
	if err != nil || !loaded.Pinned {
		t.Fatal("pin was not durable", loaded, err)
	}
	change(0, store.Change{Kind: "rename_board", Name: "Active pinned board"})
	check(0, 1, 51, 50)
	change(2, store.Change{Kind: "rename_board", Name: "Active unpinned board"})
	check(0, 1, 2, 51)
	change(0, store.Change{Kind: "pin_board", Pinned: false})
	change(1, store.Change{Kind: "pin_board", Pinned: false})
	check(2, 0, 51, 50)
	links, err := s.BoardLinks(ctx, owner)
	if err != nil || links[0].ID != boards[2].ID || links[1].ID != boards[0].ID {
		t.Fatal("pinning must not change saved activity", links, err)
	}
}

func TestPinBoardAPI(t *testing.T) {
	s := testStorage(t)
	owner, other := uuid.New(), uuid.New()
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Board", "simple")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, body string
		who        uuid.UUID
		origin     string
		signed     bool
		want       int
	}{
		{"unsigned", `{"kind":"pin_board","revision":1,"pinned":true}`, owner, testOrigin, false, 401},
		{"origin", `{"kind":"pin_board","revision":1,"pinned":true}`, owner, "https://other.example", true, 403},
		{"other owner", `{"kind":"pin_board","revision":1,"pinned":true}`, other, testOrigin, true, 404},
		{"invalid flag", `{"kind":"pin_board","revision":1,"pinned":"true"}`, owner, testOrigin, true, 422},
		{"pin", `{"kind":"pin_board","revision":1,"pinned":true}`, owner, testOrigin, true, 200},
		{"stale", `{"kind":"pin_board","revision":1,"pinned":false}`, owner, testOrigin, true, 409},
		{"unpin", `{"kind":"pin_board","revision":2,"pinned":false}`, owner, testOrigin, true, 200},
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
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
		})
	}
	loaded, err := s.Board(t.Context(), owner, b.ID)
	if err != nil || loaded.Pinned || loaded.Revision != 3 {
		t.Fatal(loaded, err)
	}
}

func TestRenameAndDeleteCardAPI(t *testing.T) {
	s := testStorage(t)
	owner, other := uuid.New(), uuid.New()
	signer := newTestSigner(t, testOrigin)
	handler, err := New(config.Config{Origin: testOrigin}, s, signer.verifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateBoard(t.Context(), owner, uuid.NewString(), "Before", "simple")
	if err != nil {
		t.Fatal(err)
	}
	cardID := uuid.NewString()
	b, err = s.Change(t.Context(), owner, b.ID, store.Change{Kind: "create_card", Revision: b.Revision, ID: cardID, Title: "Task", Color: "Slate", ColumnID: b.ColumnIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, body string
		who        uuid.UUID
		origin     string
		signed     bool
		want       int
	}{
		{"unsigned", `{"kind":"rename_board","revision":2,"name":"After"}`, owner, testOrigin, false, 401},
		{"origin", `{"kind":"delete_card","revision":2,"id":"` + cardID + `"}`, owner, "https://other.example", true, 403},
		{"other rename", `{"kind":"rename_board","revision":2,"name":"After"}`, other, testOrigin, true, 404},
		{"other delete", `{"kind":"delete_card","revision":2,"id":"` + cardID + `"}`, other, testOrigin, true, 404},
		{"blank", `{"kind":"rename_board","revision":2,"name":" "}`, owner, testOrigin, true, 422},
		{"stale rename", `{"kind":"rename_board","revision":1,"name":"After"}`, owner, testOrigin, true, 409},
		{"rename", `{"kind":"rename_board","revision":2,"name":" After "}`, owner, testOrigin, true, 200},
		{"stale delete", `{"kind":"delete_card","revision":2,"id":"` + cardID + `"}`, owner, testOrigin, true, 409},
		{"missing", `{"kind":"delete_card","revision":3,"id":"` + uuid.NewString() + `"}`, owner, testOrigin, true, 404},
		{"delete", `{"kind":"delete_card","revision":3,"id":"` + cardID + `"}`, owner, testOrigin, true, 200},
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
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
		})
	}
	loaded, err := s.Board(t.Context(), owner, b.ID)
	if err != nil || loaded.Name != "After" || loaded.Revision != 4 || len(loaded.Cards) != 0 {
		t.Fatal(loaded, err)
	}
	links, err := s.BoardLinks(t.Context(), owner)
	if err != nil || len(links) != 1 || links[0].Name != "After" {
		t.Fatal(links, err)
	}
}
