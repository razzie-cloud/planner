// Package app serves the signed-in Planner and owner-scoped mutations.
package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/razzie-cloud/planner/internal/config"
	"github.com/razzie-cloud/planner/internal/gatewayidentity"
	"github.com/razzie-cloud/planner/internal/health"
	"github.com/razzie-cloud/planner/internal/logging"
	"github.com/razzie-cloud/planner/internal/store"
	"github.com/razzie-cloud/planner/internal/web"
)

type Server struct {
	cfg      config.Config
	store    *store.Store
	verifier *gatewayidentity.Verifier
	health   *health.Monitor
	host     string
	mux      *http.ServeMux
}
type identityKey struct{}
type identity struct {
	ID    uuid.UUID
	Name  string
	Admin bool
}

func user(r *http.Request) identity { return r.Context().Value(identityKey{}).(identity) }
func New(cfg config.Config, storage *store.Store, verifier *gatewayidentity.Verifier, monitor *health.Monitor) (http.Handler, error) {
	origin, e := url.Parse(cfg.Origin)
	if e != nil || origin.Host == "" || verifier == nil {
		return nil, errors.New("Planner requires origin and signed identity")
	}
	a := &Server{cfg, storage, verifier, monitor, origin.Host, http.NewServeMux()}
	a.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/boards", http.StatusSeeOther) })
	a.mux.HandleFunc("GET /boards", a.page)
	a.mux.HandleFunc("GET /boards/{id}", a.page)
	a.mux.HandleFunc("GET /types", a.page)
	a.mux.HandleFunc("GET /api/boards/{id}", a.boardState)
	a.mux.HandleFunc("POST /api/types", a.createType)
	a.mux.HandleFunc("POST /api/boards", a.createBoard)
	a.mux.HandleFunc("POST /api/boards/{id}", a.changeBoard)
	a.mux.HandleFunc("POST /api/boards/{id}/delete", a.deleteBoard)
	return logging.Middleware(a), nil
}
func (a *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
	if r.Host != a.host {
		host := r.Host
		if h, _, e := net.SplitHostPort(host); e == nil {
			host = h
		}
		ip := net.ParseIP(host)
		if (host == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsPrivate())) && a.health.Handle(w, r) {
			return
		}
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/static/") {
		logging.SetRoute(r.Context(), "/static/")
		web.ServeStatic(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	language := requestLanguage(r)
	w.Header().Set("Content-Language", language.Tag())
	w.Header().Set("Vary", "Accept-Language")
	_, pattern := a.mux.Handler(r)
	logging.SetRoute(ctx, pattern)
	if a.verifier.Verify(r, false) != nil {
		w.Header().Set("HX-Refresh", "true")
		reply(w, 401, map[string]string{"error": language.T("Your cloud session expired. Reload to sign in again.")})
		return
	}
	id, e := uuid.Parse(r.Header.Get("X-Auth-Request-User"))
	if e != nil || id == uuid.Nil {
		http.Error(w, language.T("Verified identity required."), 403)
		return
	}
	if r.Method == http.MethodPost {
		if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != a.cfg.Origin {
			reply(w, 403, map[string]string{"error": language.T("Submit this change from Planner.")})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	}
	a.mux.ServeHTTP(w, r.WithContext(context.WithValue(ctx, identityKey{}, identity{id, r.Header.Get("X-Auth-Request-Name"), a.verifier.IsAdmin(r)})))
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decode(r *http.Request, v any) bool {
	kind, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || kind != "application/json" {
		return false
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func (a *Server) failure(w http.ResponseWriter, r *http.Request, err error) {
	status, message := 500, "Planner could not load or save this change. Try again."
	switch {
	case errors.Is(err, sql.ErrNoRows):
		status, message = 404, "This board or card is unavailable."
	case errors.Is(err, store.ErrInvalid):
		status, message = 422, "Check the names, column choices and description lengths."
	case errors.Is(err, store.ErrConflict):
		status, message = 409, "The saved board changed. Your draft is kept. Reload the board before applying this change."
	case errors.Is(err, store.ErrLimit):
		status, message = 422, "This account, board or type has reached its capacity."
	default:
		logging.Fail(r.Context(), slog.LevelError, "planner_state", err)
	}
	reply(w, status, map[string]string{"error": requestLanguage(r).T(message)})
}
func (a *Server) boardState(w http.ResponseWriter, r *http.Request) {
	b, e := a.store.Board(r.Context(), user(r).ID, r.PathValue("id"))
	if e != nil {
		a.failure(w, r, e)
		return
	}
	reply(w, 200, b)
}
func (a *Server) createType(w http.ResponseWriter, r *http.Request) {
	var t store.Type
	if !decode(r, &t) {
		a.failure(w, r, store.ErrInvalid)
		return
	}
	if e := a.store.CreateType(r.Context(), user(r).ID, t); e != nil {
		a.failure(w, r, e)
		return
	}
	types, e := a.store.Types(r.Context(), user(r).ID)
	if e != nil {
		a.failure(w, r, e)
		return
	}
	reply(w, 201, types)
}
func (a *Server) createBoard(w http.ResponseWriter, r *http.Request) {
	var v struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		TypeID string `json:"type_id"`
	}
	if !decode(r, &v) {
		a.failure(w, r, store.ErrInvalid)
		return
	}
	b, e := a.store.CreateBoard(r.Context(), user(r).ID, v.ID, v.Name, v.TypeID)
	if e != nil {
		a.failure(w, r, e)
		return
	}
	reply(w, 201, map[string]string{"url": "/boards/" + b.ID})
}
func (a *Server) changeBoard(w http.ResponseWriter, r *http.Request) {
	var c store.Change
	if !decode(r, &c) {
		a.failure(w, r, store.ErrInvalid)
		return
	}
	b, e := a.store.Change(r.Context(), user(r).ID, r.PathValue("id"), c)
	if e != nil {
		a.failure(w, r, e)
		return
	}
	reply(w, 200, b)
}

func (a *Server) deleteBoard(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int64 `json:"revision"`
	}
	if !decode(r, &input) {
		a.failure(w, r, store.ErrInvalid)
		return
	}
	if err := a.store.DeleteBoard(r.Context(), user(r).ID, r.PathValue("id"), input.Revision); err != nil {
		a.failure(w, r, err)
		return
	}
	reply(w, 200, map[string]string{"url": "/boards"})
}

type pageData struct {
	Screen string        `json:"screen"`
	Board  *store.Board  `json:"board"`
	Boards []store.Board `json:"boards"`
	Types  []store.Type  `json:"types"`
	More   bool          `json:"more"`
	Page   int           `json:"page"`
}

func requestLanguage(r *http.Request) web.Language {
	return web.SelectLanguage(strings.Join(r.Header.Values("Accept-Language"), ","))
}

type view struct {
	web.Language
	Screen, Title, State, Home, Account string
	User                                identity
	BoardLinks                          []store.BoardLink
	CurrentBoard                        string
}

func (a *Server) page(w http.ResponseWriter, r *http.Request) {
	d := pageData{Screen: "boards"}
	if r.URL.Path == "/types" {
		d.Screen = "types"
	}
	if r.PathValue("id") != "" {
		d.Screen = "board"
		b, e := a.store.Board(r.Context(), user(r).ID, r.PathValue("id"))
		if e != nil {
			a.failure(w, r, e)
			return
		}
		d.Board = &b
	}
	var e error
	if d.Screen == "boards" {
		if p := r.URL.Query().Get("page"); p != "" {
			d.Page, e = strconv.Atoi(p)
			if e != nil {
				a.failure(w, r, store.ErrInvalid)
				return
			}
		}
		d.Boards, d.More, e = a.store.Boards(r.Context(), user(r).ID, d.Page)
		if e != nil {
			a.failure(w, r, e)
			return
		}
	}
	if d.Screen != "board" {
		d.Types, e = a.store.Types(r.Context(), user(r).ID)
		if e != nil {
			a.failure(w, r, e)
			return
		}
	}
	raw, e := json.Marshal(d)
	if e != nil {
		a.failure(w, r, e)
		return
	}
	title := requestLanguage(r).T("Your boards")
	if d.Screen == "types" {
		title = requestLanguage(r).T("Board types")
	}
	if d.Board != nil {
		title = d.Board.Name
	}
	links, e := a.store.BoardLinks(r.Context(), user(r).ID)
	if e != nil {
		a.failure(w, r, e)
		return
	}
	v := view{Language: requestLanguage(r), Screen: d.Screen, Title: title, State: string(raw), Home: a.cfg.LandingOrigin,
		Account: a.verifier.AccountURL(a.cfg.LandingOrigin), User: user(r), BoardLinks: links}
	if d.Board != nil {
		v.CurrentBoard = d.Board.ID
	}
	fragment := r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
	var out bytes.Buffer
	if e = web.Render(&out, v, fragment); e != nil {
		a.failure(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Vary", "Accept-Language, HX-Request, HX-History-Restore-Request")
	if fragment {
		w.Header().Set("HX-Push-Url", r.URL.RequestURI())
	}
	_, _ = w.Write(out.Bytes())
}
