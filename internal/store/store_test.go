package store

import (
	"database/sql"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestManualOrderingAndValidation(t *testing.T) {
	a, b, c := uuid.NewString(), uuid.NewString(), uuid.NewString()
	one, two, three := uuid.NewString(), uuid.NewString(), uuid.NewString()
	board := Board{Columns: []string{"A", "B", "C"}, ColumnIDs: []string{a, b, c}, Cards: []Card{{ID: one, Title: "One", Color: "Slate", Column: 0}, {ID: two, Title: "Two", Color: "Blue", Column: 1}, {ID: three, Title: "Three", Color: "Green", Column: 1}}}
	if e := apply(&board, Change{Kind: "move_card", ID: one, ColumnID: b, Before: three}, 1024); e != nil {
		t.Fatal(e)
	}
	if board.Cards[1].ID != one || board.Cards[1].Column != 1 {
		t.Fatal("wrong insertion", board.Cards)
	}
	if e := apply(&board, Change{Kind: "move_column", ColumnID: b, Before: a}, 1024); e != nil {
		t.Fatal(e)
	}
	if board.Columns[0] != "B" {
		t.Fatal(board.Columns)
	}
	for _, card := range board.Cards {
		if card.Column != 0 {
			t.Fatal("card detached from moved column")
		}
	}
	if e := apply(&board, Change{Kind: "move_card", ID: one, ColumnID: uuid.NewString()}, 1024); e != ErrInvalid {
		t.Fatal(e)
	}
	if e := apply(&board, Change{Kind: "color", ID: one, Color: "url(evil)"}, 1024); e != ErrInvalid {
		t.Fatal(e)
	}
	if ValidType(Type{ID: uuid.NewString(), Name: " ", Columns: []string{"X"}}) {
		t.Fatal("blank name")
	}
	if ValidType(Type{ID: uuid.NewString(), Name: "Type", Columns: []string{}}) {
		t.Fatal("no columns")
	}
	if !ValidType(Type{ID: uuid.NewString(), Name: "Type", Description: "**Markdown**", Columns: []string{"X", "X"}}) {
		t.Fatal("valid custom type")
	}
}

func TestAllCardColors(t *testing.T) {
	board := Board{Columns: []string{"A"}, ColumnIDs: []string{uuid.NewString()}}
	id := uuid.NewString()
	for i, color := range Colors {
		kind := "color"
		if i == 0 {
			kind = "create_card"
		}
		if err := apply(&board, Change{Kind: kind, ID: id, Title: "Card", ColumnID: board.ColumnIDs[0], Color: color}, 1024); err != nil {
			t.Fatalf("%s: %v", color, err)
		}
		if board.Cards[0].Color != color {
			t.Fatalf("color %s not applied", color)
		}
	}
}

func TestRenameAndDeleteCard(t *testing.T) {
	one, two, three := uuid.NewString(), uuid.NewString(), uuid.NewString()
	b := Board{Name: "Before", Cards: []Card{{ID: one}, {ID: two}, {ID: three}}}
	for _, name := range []string{" ", strings.Repeat("x", 101), "bad\x00name"} {
		if err := apply(&b, Change{Kind: "rename_board", Name: name}, 1024); err != ErrInvalid || b.Name != "Before" {
			t.Fatalf("invalid rename: %q, %v", name, err)
		}
	}
	if err := apply(&b, Change{Kind: "rename_board", Name: "  New board  "}, 1024); err != nil || b.Name != "New board" {
		t.Fatal(b, err)
	}
	if err := apply(&b, Change{Kind: "delete_card", ID: two}, 1024); err != nil || len(b.Cards) != 2 || b.Cards[0].ID != one || b.Cards[1].ID != three {
		t.Fatal(b, err)
	}
	if err := apply(&b, Change{Kind: "delete_card", ID: two}, 1024); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	for _, id := range []string{one, three} {
		if err := apply(&b, Change{Kind: "delete_card", ID: id}, 1024); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.Cards) != 0 {
		t.Fatal(b.Cards)
	}
}

func TestCardCapacityOnlyBlocksAdditions(t *testing.T) {
	b := Board{Columns: []string{"A"}, ColumnIDs: []string{uuid.NewString()}}
	for range 1024 {
		if err := apply(&b, Change{Kind: "create_card", ID: uuid.NewString(), Title: "Card", Color: "Slate", ColumnID: b.ColumnIDs[0]}, 1024); err != nil {
			t.Fatal("default capacity must allow 1024 cards", err)
		}
	}
	if err := apply(&b, Change{Kind: "create_card", ID: uuid.NewString(), Title: "Extra", Color: "Slate", ColumnID: b.ColumnIDs[0]}, 1024); err != ErrLimit {
		t.Fatal("capacity not enforced", err)
	}
	// Lowering an operator limit must leave existing boards editable.
	if err := apply(&b, Change{Kind: "edit_card", ID: b.Cards[0].ID, Title: "Edited", Color: "Gold"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := apply(&b, Change{Kind: "delete_card", ID: b.Cards[0].ID}, 1); err != nil || len(b.Cards) != 1023 {
		t.Fatal(err)
	}
	if err := apply(&b, Change{Kind: "create_card", ID: uuid.NewString(), Title: "Raised", Color: "Slate", ColumnID: b.ColumnIDs[0]}, 2048); err != nil {
		t.Fatal("raised capacity ignored", err)
	}
}

func TestColorNamesValidation(t *testing.T) {
	b := Board{ColorNames: map[string]string{"Gold": "Original"}}
	for _, names := range []map[string]string{
		{"unknown": "Label"}, {"gold": "Label"}, {"Blue": strings.Repeat("x", 81)},
		{"Blue": "bad\x00name"}, {"Blue": string([]byte{0xff})},
	} {
		if err := apply(&b, Change{Kind: "color_names", ColorNames: names}, 1024); err != ErrInvalid || b.ColorNames["Gold"] != "Original" {
			t.Fatal("invalid names changed the board", err, b.ColorNames)
		}
	}
	names := map[string]string{}
	for _, color := range Colors {
		names[color] = "  " + strings.Repeat("ű", 80) + "  "
	}
	if err := apply(&b, Change{Kind: "color_names", ColorNames: names}, 1024); err != nil || len(b.ColorNames) != 12 || b.ColorNames["Gold"] != strings.Repeat("ű", 80) {
		t.Fatal("valid Unicode names", err, b.ColorNames)
	}
	if err := apply(&b, Change{Kind: "color_names", ColorNames: map[string]string{"Gold": "  "}}, 1024); err != nil || len(b.ColorNames) != 0 {
		t.Fatal("empty names must restore defaults", err, b.ColorNames)
	}
}
