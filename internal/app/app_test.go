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
	return store.New(database)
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
