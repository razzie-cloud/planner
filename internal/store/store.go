// Package store owns each user's planner records and serializes board changes.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

var ErrInvalid = errors.New("invalid planner input")
var ErrConflict = errors.New("the board changed; reload before applying this change")
var ErrLimit = errors.New("planner capacity reached")

const PageSize = 50

var Colors = []string{"Slate", "Blue", "Green", "Gold", "Rose", "Violet", "Teal", "Cyan", "Lime", "Orange", "Red", "Pink"}

type Type struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Columns     []string `json:"columns"`
	Builtin     bool     `json:"builtin"`
}
type Card struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Column      int    `json:"column"`
}
type Board struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	BuiltinType string            `json:"builtin_type,omitempty"`
	Columns     []string          `json:"columns"`
	ColumnIDs   []string          `json:"column_ids"`
	Cards       []Card            `json:"cards"`
	Revision    int64             `json:"revision"`
	Pinned      bool              `json:"pinned"`
	ColorNames  map[string]string `json:"color_names,omitempty"`
}
type Limits struct {
	MaxBoards, MaxCardsPerBoard int
}

type Store struct {
	db     *sql.DB
	limits Limits
}

func New(db *sql.DB, limits Limits) *Store { return &Store{db: db, limits: limits} }
func Defaults() []Type {
	return []Type{
		{ID: "simple", Name: "Simple", Description: "A little structure for everyday plans.", Columns: []string{"To do", "Doing", "Done"}, Builtin: true},
		{ID: "kanban", Name: "Kanban", Description: "Keep ideas in **Backlog**, then pull them into your day.\n\nMove each card when you’re ready.", Columns: []string{"Backlog", "To do", "In progress", "Done"}, Builtin: true},
		{ID: "weekly", Name: "Weekly plan", Description: "Spread the week out in front of you. **You** decide what goes where.", Columns: []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"}, Builtin: true},
	}
}
func validID(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id != uuid.Nil && id.String() == s
}
func text(s string, n int, required bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= n && !strings.ContainsRune(s, 0) && (!required || strings.TrimSpace(s) != "")
}
func ValidType(t Type) bool {
	if !validID(t.ID) || !text(t.Name, 100, true) || !text(t.Description, 10000, false) || len(t.Columns) < 1 || len(t.Columns) > 64 {
		return false
	}
	for _, c := range t.Columns {
		if !text(c, 80, true) {
			return false
		}
	}
	return true
}
func validCard(c Card) bool {
	ok := false
	for _, color := range Colors {
		ok = ok || c.Color == color
	}
	return validID(c.ID) && text(c.Title, 160, true) && text(c.Description, 10000, false) && ok
}
func (s *Store) Types(ctx context.Context, owner uuid.UUID) ([]Type, error) {
	types := Defaults()
	rows, err := s.db.QueryContext(ctx, "SELECT id,name,description,columns FROM board_types WHERE owner=$1 ORDER BY name,id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t Type
		var raw []byte
		if err = rows.Scan(&t.ID, &t.Name, &t.Description, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &t.Columns); err != nil {
			return nil, err
		}
		types = append(types, t)
	}
	return types, rows.Err()
}
func (s *Store) CreateType(ctx context.Context, owner uuid.UUID, t Type) error {
	if owner == uuid.Nil || !ValidType(t) {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize the per-owner type limit and idempotent create without pool nesting.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", owner.String()); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM board_types WHERE owner=$1", owner).Scan(&count); err != nil {
		return err
	}
	var existing Type
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT name,description,columns FROM board_types WHERE owner=$1 AND id=$2", owner, t.ID).Scan(&existing.Name, &existing.Description, &raw)
	if err == nil {
		var old []string
		if json.Unmarshal(raw, &old) != nil || existing.Name != t.Name || existing.Description != t.Description || strings.Join(old, "\x00") != strings.Join(t.Columns, "\x00") {
			return ErrConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if count >= 200 {
		return ErrLimit
	}
	raw, _ = json.Marshal(t.Columns)
	_, err = tx.ExecContext(ctx, "INSERT INTO board_types(owner,id,name,description,columns) VALUES($1,$2,$3,$4,$5)", owner, t.ID, t.Name, t.Description, raw)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CreateBoard(ctx context.Context, owner uuid.UUID, id, name, typeID string) (Board, error) {
	if owner == uuid.Nil || !validID(id) || !text(name, 100, true) {
		return Board{}, ErrInvalid
	}
	types, err := s.Types(ctx, owner)
	if err != nil {
		return Board{}, err
	}
	var selected *Type
	for i := range types {
		if types[i].ID == typeID {
			selected = &types[i]
			break
		}
	}
	if selected == nil {
		return Board{}, ErrInvalid
	}
	b := Board{ID: id, Name: strings.TrimSpace(name), Type: selected.Name, Columns: append([]string(nil), selected.Columns...), Cards: []Card{}, Revision: 1}
	if selected.Builtin {
		b.BuiltinType = selected.ID
	}
	for range b.Columns {
		b.ColumnIDs = append(b.ColumnIDs, uuid.NewString())
	}
	raw, _ := json.Marshal(b)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Board{}, err
	}
	defer tx.Rollback()
	// Use the same per-owner lock as type creation: concurrent creates cannot
	// exceed capacity, and every query uses this transaction's connection.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", owner.String()); err != nil {
		return Board{}, err
	}
	current, err := readBoard(tx.QueryRowContext(ctx, "SELECT data,revision FROM boards WHERE owner=$1 AND id=$2", owner, id))
	if err == nil {
		if current.Name != b.Name || current.Type != b.Type {
			return Board{}, ErrConflict
		}
		// A retry remains successful even if the configured limit was lowered.
		return current, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Board{}, err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM boards WHERE owner=$1", owner).Scan(&count); err != nil {
		return Board{}, err
	}
	if count >= s.limits.MaxBoards {
		return Board{}, ErrLimit
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO boards(owner,id,data) VALUES($1,$2,$3)", owner, id, raw); err != nil {
		return Board{}, err
	}
	return b, tx.Commit()
}
func readBoard(row interface{ Scan(...any) error }) (Board, error) {
	var b Board
	var raw []byte
	var rev int64
	if err := row.Scan(&raw, &rev); err != nil {
		return b, err
	}
	err := json.Unmarshal(raw, &b)
	b.Revision = rev
	return b, err
}
func (s *Store) Board(ctx context.Context, owner uuid.UUID, id string) (Board, error) {
	if !validID(id) {
		return Board{}, sql.ErrNoRows
	}
	return readBoard(s.db.QueryRowContext(ctx, "SELECT data,revision FROM boards WHERE owner=$1 AND id=$2", owner, id))
}

// Boards omits descriptions while keeping the ordered column counts for previews.
func (s *Store) Boards(ctx context.Context, owner uuid.UUID, page int) ([]Board, bool, error) {
	if page < 0 || page > 10000 {
		return nil, false, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT jsonb_set(data,'{cards}',COALESCE((SELECT jsonb_agg(jsonb_build_object('column',c->'column','color',c->'color')) FROM jsonb_array_elements(data->'cards') c),'[]'::jsonb)),revision FROM boards WHERE owner=$1 ORDER BY (data @> '{"pinned":true}') DESC,updated_at DESC,id DESC LIMIT $2 OFFSET $3`, owner, PageSize+1, page*PageSize)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	boards := []Board{}
	for rows.Next() {
		b, e := readBoard(rows)
		if e != nil {
			return nil, false, e
		}
		boards = append(boards, b)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(boards) > PageSize
	if more {
		boards = boards[:PageSize]
	}
	return boards, more, nil
}

type BoardLink struct {
	ID, Name string
}

func (s *Store) BoardLinks(ctx context.Context, owner uuid.UUID) ([]BoardLink, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,data->>'name' FROM boards WHERE owner=$1 ORDER BY updated_at DESC,id DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var links []BoardLink
	for rows.Next() {
		var link BoardLink
		if err := rows.Scan(&link.ID, &link.Name); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (s *Store) DeleteBoard(ctx context.Context, owner uuid.UUID, id string, revision int64) error {
	if !validID(id) || revision < 1 {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current int64
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM boards WHERE owner=$1 AND id=$2 FOR UPDATE", owner, id).Scan(&current); err != nil {
		return err
	}
	if current != revision {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM boards WHERE owner=$1 AND id=$2", owner, id); err != nil {
		return err
	}
	return tx.Commit()
}

type Change struct {
	Kind        string            `json:"kind"`
	Pinned      bool              `json:"pinned"`
	Name        string            `json:"name"`
	Revision    int64             `json:"revision"`
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Color       string            `json:"color"`
	ColumnID    string            `json:"column_id"`
	Before      string            `json:"before"`
	ColorNames  map[string]string `json:"color_names"`
}

func index(values []string, s string) int {
	for i, v := range values {
		if v == s {
			return i
		}
	}
	return -1
}
func apply(b *Board, c Change, maxCards int) error {
	column := index(b.ColumnIDs, c.ColumnID)
	ci := -1
	for i := range b.Cards {
		if b.Cards[i].ID == c.ID {
			ci = i
			break
		}
	}
	switch c.Kind {
	case "color_names":
		names := make(map[string]string)
		for color, name := range c.ColorNames {
			name = strings.TrimSpace(name)
			if index(Colors, color) < 0 || !text(name, 80, false) {
				return ErrInvalid
			}
			if name != "" {
				names[color] = name
			}
		}
		b.ColorNames = names
	case "pin_board":
		b.Pinned = c.Pinned
	case "rename_board":
		name := strings.TrimSpace(c.Name)
		if !text(name, 100, true) {
			return ErrInvalid
		}
		b.Name = name
	case "delete_card":
		if ci < 0 {
			return sql.ErrNoRows
		}
		b.Cards = append(b.Cards[:ci], b.Cards[ci+1:]...)
	case "create_card":
		card := Card{c.ID, strings.TrimSpace(c.Title), c.Description, c.Color, column}
		if !validCard(card) || column < 0 {
			return ErrInvalid
		}
		if ci >= 0 {
			return ErrConflict
		}
		if len(b.Cards) >= maxCards {
			return ErrLimit
		}
		b.Cards = append(b.Cards, card)
	case "edit_card":
		if ci < 0 {
			return sql.ErrNoRows
		}
		card := b.Cards[ci]
		card.Title = strings.TrimSpace(c.Title)
		card.Description = c.Description
		card.Color = c.Color
		if !validCard(card) {
			return ErrInvalid
		}
		b.Cards[ci] = card
	case "color":
		if ci < 0 {
			return sql.ErrNoRows
		}
		card := b.Cards[ci]
		card.Color = c.Color
		if !validCard(card) {
			return ErrInvalid
		}
		b.Cards[ci] = card
	case "move_card":
		if ci < 0 {
			return sql.ErrNoRows
		}
		if column < 0 {
			return ErrInvalid
		}
		if c.Before == c.ID {
			return nil
		}
		position := -1
		for i, card := range b.Cards {
			if card.ID == c.Before && card.Column == column {
				position = i
				break
			}
		}
		if c.Before != "" && position < 0 {
			return ErrInvalid
		}
		card := b.Cards[ci]
		b.Cards = append(b.Cards[:ci], b.Cards[ci+1:]...)
		card.Column = column
		if position >= 0 {
			if position > ci {
				position--
			}
		} else {
			position = len(b.Cards)
			for i := len(b.Cards) - 1; i >= 0; i-- {
				if b.Cards[i].Column == column {
					position = i + 1
					break
				}
			}
		}
		b.Cards = append(b.Cards, Card{})
		copy(b.Cards[position+1:], b.Cards[position:])
		b.Cards[position] = card
	case "move_column":
		if column < 0 {
			return ErrInvalid
		}
		before := index(b.ColumnIDs, c.Before)
		if c.Before != "" && before < 0 {
			return ErrInvalid
		}
		if before == column {
			return nil
		}
		order := []int{}
		for i := range b.Columns {
			if i != column {
				order = append(order, i)
			}
		}
		position := len(order)
		for i, v := range order {
			if v == before {
				position = i
				break
			}
		}
		order = append(order, 0)
		copy(order[position+1:], order[position:])
		order[position] = column
		names, ids := []string{}, []string{}
		inverse := make([]int, len(order))
		for i, old := range order {
			names = append(names, b.Columns[old])
			ids = append(ids, b.ColumnIDs[old])
			inverse[old] = i
		}
		b.Columns, b.ColumnIDs = names, ids
		for i := range b.Cards {
			b.Cards[i].Column = inverse[b.Cards[i].Column]
		}
	default:
		return ErrInvalid
	}
	return nil
}
func (s *Store) Change(ctx context.Context, owner uuid.UUID, id string, c Change) (Board, error) {
	if !validID(id) || c.Revision < 1 {
		return Board{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Board{}, err
	}
	defer tx.Rollback()
	b, err := readBoard(tx.QueryRowContext(ctx, "SELECT data,revision FROM boards WHERE owner=$1 AND id=$2 FOR UPDATE", owner, id))
	if err != nil {
		return b, err
	}
	// An acknowledged create retried after a lost response must not duplicate a card.
	if c.Kind == "create_card" {
		for _, card := range b.Cards {
			if card.ID == c.ID && card.Title == strings.TrimSpace(c.Title) && card.Description == c.Description && card.Color == c.Color {
				return b, nil
			}
		}
	}
	if b.Revision != c.Revision {
		return b, ErrConflict
	}
	if err = apply(&b, c, s.limits.MaxCardsPerBoard); err != nil {
		return Board{}, err
	}
	b.Revision++
	raw, err := json.Marshal(b)
	if err != nil {
		return Board{}, err
	}
	if len(raw) > 8<<20 {
		return Board{}, ErrLimit
	}
	_, err = tx.ExecContext(ctx, "UPDATE boards SET data=$3,revision=$4,updated_at=CASE WHEN $5 THEN updated_at ELSE clock_timestamp() END WHERE owner=$1 AND id=$2", owner, id, raw, b.Revision, c.Kind == "pin_board")
	if err != nil {
		return Board{}, err
	}
	return b, tx.Commit()
}
