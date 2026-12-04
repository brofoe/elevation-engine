// Package store keeps slides (scanned runs), their rendered tiles and the
// notes pinned on them in one SQLite file, like the image store of a
// pathology image management system: each slide gets an accession number,
// its scan is stored once and never changed, tiles are a cache that can
// be rebuilt from the scan, and notes belong to the slide (ADR-0017).
//
// It uses modernc.org/sqlite, a pure-Go SQLite, so the app stays one
// binary with no C toolchain. Besides main and server, this is the only
// package that does I/O.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// ErrNotFound is returned when a slide or note doesn't exist.
var ErrNotFound = errors.New("not found")

// Store is an open slide store. It is safe for concurrent use.
type Store struct {
	db *sql.DB
}

// migrations upgrade the schema one step each; PRAGMA user_version counts
// the steps applied. Never edit a step that has shipped: add one.
var migrations = []string{
	`CREATE TABLE slides (
		id          INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: tiles are cached by accession
		accession   TEXT    NOT NULL UNIQUE,
		title       TEXT    NOT NULL,
		created     TEXT    NOT NULL,          -- RFC 3339, UTC
		mode        TEXT    NOT NULL,
		floors      INTEGER NOT NULL,
		cars        INTEGER NOT NULL,
		seconds     REAL    NOT NULL,
		width       INTEGER NOT NULL,          -- full-resolution image size, px
		height      INTEGER NOT NULL,
		hash        TEXT    NOT NULL,          -- SHA-256 of the uncompressed scan
		summary     TEXT    NOT NULL,          -- JSON: live metrics at the last tick
		scenario    TEXT    NOT NULL,          -- JSON: the project file that replays the run
		scan        BLOB    NOT NULL           -- gzip: the scan (slide.Scan.Encode)
	);
	CREATE TABLE tiles (
		slide_id INTEGER NOT NULL REFERENCES slides(id) ON DELETE CASCADE,
		rev      INTEGER NOT NULL,             -- slide.RenderVersion that drew it
		level    INTEGER NOT NULL,
		col      INTEGER NOT NULL,
		row      INTEGER NOT NULL,
		png      BLOB    NOT NULL,
		PRIMARY KEY (slide_id, rev, level, col, row)
	) WITHOUT ROWID;
	CREATE TABLE notes (
		id       INTEGER PRIMARY KEY,
		slide_id INTEGER NOT NULL REFERENCES slides(id) ON DELETE CASCADE,
		x        REAL    NOT NULL,             -- full-resolution image px (= tick)
		y        REAL    NOT NULL,
		text     TEXT    NOT NULL,
		created  TEXT    NOT NULL
	);
	CREATE INDEX notes_slide ON notes(slide_id);`,
}

// Open opens (or creates) the store at path and brings its schema up to
// date. Use ":memory:" for a throwaway store in tests.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: SQLite has one writer anyway, and a ":memory:"
	// database exists per connection.
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("slide store %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("schema version %d is newer than this program (%d): use a newer Elevation Engine", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the store.
func (s *Store) Close() error { return s.db.Close() }

// Slide is a stored slide's record, without its scan.
type Slide struct {
	ID        int64     `json:"-"`
	Accession string    `json:"accession"` // RUN-2026-000001
	Title     string    `json:"title"`
	Created   time.Time `json:"created"`
	Mode      string    `json:"mode"`
	Floors    int       `json:"floors"`
	Cars      int       `json:"cars"`
	Seconds   float64   `json:"seconds"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Hash      string    `json:"hash"`
	Summary   string    `json:"-"` // JSON
	ScanBytes int       `json:"scanBytes"`
}

// NewSlide is what CreateSlide stores.
type NewSlide struct {
	Title    string
	Created  time.Time
	Mode     string
	Floors   int
	Cars     int
	Seconds  float64
	Width    int
	Height   int
	Hash     string
	Summary  []byte // JSON
	Scenario []byte // JSON
	Scan     []byte // gzip
}

// CreateSlide stores a slide and gives it the next accession number of
// its year: RUN-<year>-<id, 6 digits>.
func (s *Store) CreateSlide(ctx context.Context, n NewSlide) (Slide, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Slide{}, err
	}
	defer tx.Rollback()
	created := n.Created.UTC().Truncate(time.Second)
	res, err := tx.ExecContext(ctx, `INSERT INTO slides
		(accession, title, created, mode, floors, cars, seconds, width, height, hash, summary, scenario, scan)
		VALUES ('', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Title, created.Format(time.RFC3339), n.Mode, n.Floors, n.Cars, n.Seconds, n.Width, n.Height, n.Hash,
		string(n.Summary), string(n.Scenario), n.Scan)
	if err != nil {
		return Slide{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Slide{}, err
	}
	acc := fmt.Sprintf("RUN-%d-%06d", created.Year(), id)
	if _, err := tx.ExecContext(ctx, `UPDATE slides SET accession = ? WHERE id = ?`, acc, id); err != nil {
		return Slide{}, err
	}
	if err := tx.Commit(); err != nil {
		return Slide{}, err
	}
	return s.Slide(ctx, acc)
}

const slideCols = `id, accession, title, created, mode, floors, cars, seconds, width, height, hash, summary, length(scan)`

func scanSlide(row interface{ Scan(...any) error }) (Slide, error) {
	var sl Slide
	var created string
	err := row.Scan(&sl.ID, &sl.Accession, &sl.Title, &created, &sl.Mode, &sl.Floors, &sl.Cars, &sl.Seconds,
		&sl.Width, &sl.Height, &sl.Hash, &sl.Summary, &sl.ScanBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return Slide{}, ErrNotFound
	}
	if err != nil {
		return Slide{}, err
	}
	sl.Created, _ = time.Parse(time.RFC3339, created)
	return sl, nil
}

// Slide returns the slide with an accession number.
func (s *Store) Slide(ctx context.Context, accession string) (Slide, error) {
	return scanSlide(s.db.QueryRowContext(ctx, `SELECT `+slideCols+` FROM slides WHERE accession = ?`, accession))
}

// Slides lists every slide, newest first.
func (s *Store) Slides(ctx context.Context) ([]Slide, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+slideCols+` FROM slides ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Slide{}
	for rows.Next() {
		sl, err := scanSlide(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

// Scan returns a slide's compressed scan.
func (s *Store) Scan(ctx context.Context, id int64) ([]byte, error) {
	var b []byte
	err := s.db.QueryRowContext(ctx, `SELECT scan FROM slides WHERE id = ?`, id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// Scenario returns the project file (JSON) that replays a slide's run.
func (s *Store) Scenario(ctx context.Context, id int64) ([]byte, error) {
	var b string
	err := s.db.QueryRowContext(ctx, `SELECT scenario FROM slides WHERE id = ?`, id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return []byte(b), err
}

// DeleteSlide deletes a slide with its tiles and notes.
func (s *Store) DeleteSlide(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM slides WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Tile returns a cached tile drawn by renderer version rev, or ok false.
func (s *Store) Tile(ctx context.Context, id int64, rev, level, col, row int) (png []byte, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT png FROM tiles WHERE slide_id = ? AND rev = ? AND level = ? AND col = ? AND row = ?`,
		id, rev, level, col, row).Scan(&png)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return png, err == nil, err
}

// PutTile caches a tile drawn by renderer version rev, and drops that
// slide's tiles from other versions.
func (s *Store) PutTile(ctx context.Context, id int64, rev, level, col, row int, png []byte) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM tiles WHERE slide_id = ? AND rev <> ?`, id, rev); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO tiles (slide_id, rev, level, col, row, png) VALUES (?, ?, ?, ?, ?, ?)`,
		id, rev, level, col, row, png)
	return err
}

// Note is a note pinned to a point on a slide.
type Note struct {
	ID      int64     `json:"id"`
	X       float64   `json:"x"` // full-resolution image px
	Y       float64   `json:"y"`
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
}

// AddNote pins a note on a slide.
func (s *Store) AddNote(ctx context.Context, id int64, n Note) (Note, error) {
	n.Created = n.Created.UTC().Truncate(time.Second)
	res, err := s.db.ExecContext(ctx, `INSERT INTO notes (slide_id, x, y, text, created) VALUES (?, ?, ?, ?, ?)`,
		id, n.X, n.Y, n.Text, n.Created.Format(time.RFC3339))
	if err != nil {
		return Note{}, err
	}
	n.ID, err = res.LastInsertId()
	return n, err
}

// Notes lists a slide's notes, oldest first.
func (s *Store) Notes(ctx context.Context, id int64) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, x, y, text, created FROM notes WHERE slide_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		var n Note
		var created string
		if err := rows.Scan(&n.ID, &n.X, &n.Y, &n.Text, &created); err != nil {
			return nil, err
		}
		n.Created, _ = time.Parse(time.RFC3339, created)
		out = append(out, n)
	}
	return out, rows.Err()
}

// DeleteNote deletes one of a slide's notes.
func (s *Store) DeleteNote(ctx context.Context, id, noteID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE slide_id = ? AND id = ?`, id, noteID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
