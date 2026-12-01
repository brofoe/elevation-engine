package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSlidesTilesAndNotes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "slides.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 1, 15, 4, 5, 0, time.UTC)
	a, err := s.CreateSlide(ctx, NewSlide{Title: "Office 20", Created: when, Mode: "upPeak", Floors: 20, Cars: 6,
		Seconds: 300, Width: 3001, Height: 800, Hash: "abc", Summary: []byte(`{}`), Scenario: []byte(`{"version":1}`), Scan: []byte{1, 2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.CreateSlide(ctx, NewSlide{Title: "Second", Created: when, Summary: []byte(`{}`), Scenario: []byte(`{}`), Scan: []byte{9}})
	if a.Accession != "RUN-2026-000001" || b.Accession != "RUN-2026-000002" || a.ScanBytes != 3 || !a.Created.Equal(when) {
		t.Fatalf("slides %+v %+v", a, b)
	}
	list, _ := s.Slides(ctx)
	if len(list) != 2 || list[0].Accession != b.Accession {
		t.Errorf("list %+v, want newest first", list)
	}
	if scan, _ := s.Scan(ctx, a.ID); len(scan) != 3 {
		t.Errorf("scan %v", scan)
	}

	if _, ok, _ := s.Tile(ctx, a.ID, 1, 3, 0, 0); ok {
		t.Error("a tile before it was put")
	}
	if err := s.PutTile(ctx, a.ID, 1, 3, 0, 0, []byte("png")); err != nil {
		t.Fatal(err)
	}
	if png, ok, _ := s.Tile(ctx, a.ID, 1, 3, 0, 0); !ok || string(png) != "png" {
		t.Errorf("tile %q %v", png, ok)
	}
	if _, ok, _ := s.Tile(ctx, a.ID, 2, 3, 0, 0); ok {
		t.Error("a tile from another renderer version")
	}
	n, err := s.AddNote(ctx, a.ID, Note{X: 120, Y: 40, Text: "queue builds here", Created: when})
	if err != nil {
		t.Fatal(err)
	}
	if notes, _ := s.Notes(ctx, a.ID); len(notes) != 1 || notes[0].Text != n.Text {
		t.Errorf("notes %+v", notes)
	}
	if err := s.DeleteNote(ctx, b.ID, n.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted another slide's note: %v", err)
	}

	// Reopening keeps everything and doesn't re-run migrations.
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, err := s.Slide(ctx, a.Accession); err != nil || got.Title != "Office 20" {
		t.Fatalf("after reopen: %+v %v", got, err)
	}
	// Deleting a slide deletes its tiles and notes.
	if err := s.DeleteSlide(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Tile(ctx, a.ID, 1, 3, 0, 0); ok {
		t.Error("tile outlived its slide")
	}
	if notes, _ := s.Notes(ctx, a.ID); len(notes) != 0 {
		t.Error("note outlived its slide")
	}
	if _, err := s.Slide(ctx, a.Accession); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted slide: %v", err)
	}
}
