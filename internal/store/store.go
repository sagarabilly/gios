// Package store persists what GIOS has seen, so the timeline, the baselines
// and the correlation engine all grow stronger the longer it runs.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"gios/internal/model"

	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

const schema = `
CREATE TABLE IF NOT EXISTS events (
	id   TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	t0   INTEGER NOT NULL,
	t1   INTEGER NOT NULL,
	body TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS events_t1 ON events(t1);
CREATE TABLE IF NOT EXISTS samples (
	series TEXT NOT NULL,
	t      INTEGER NOT NULL,
	v      REAL NOT NULL,
	PRIMARY KEY (series, t)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS kv (
	k  TEXT PRIMARY KEY,
	at INTEGER NOT NULL,
	v  BLOB NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS reports (
	day  TEXT PRIMARY KEY,
	at   INTEGER NOT NULL,
	body TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS log (
	id   INTEGER PRIMARY KEY,
	t    INTEGER NOT NULL,
	lv   INTEGER NOT NULL,
	cat  TEXT NOT NULL,
	src  TEXT NOT NULL,
	text TEXT NOT NULL,
	ref  TEXT NOT NULL
);`

// Line is one entry of the logbook.
type Line struct {
	ID    int64  `json:"id"`
	T     int64  `json:"t"` // unix milliseconds
	Level int    `json:"lv"`
	Cat   string `json:"cat"`
	Src   string `json:"src,omitempty"`
	Text  string `json:"text"`
	Ref   string `json:"ref,omitempty"`
}

// PutLines files entries of the logbook.
func (s *Store) PutLines(l []Line) error {
	if len(l) == 0 {
		return nil
	}
	return s.tx(func(tx *sql.Tx) error {
		st, err := tx.Prepare(`INSERT OR REPLACE INTO log(id,t,lv,cat,src,text,ref) VALUES(?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, x := range l {
			if _, err := st.Exec(x.ID, x.T, x.Level, x.Cat, x.Src, x.Text, x.Ref); err != nil {
				return err
			}
		}
		return nil
	})
}

// Lines returns the last n entries, oldest first.
func (s *Store) Lines(n int) ([]Line, error) {
	rows, err := s.db.Query(`SELECT id,t,lv,cat,src,text,ref FROM (SELECT * FROM log ORDER BY id DESC LIMIT ?) ORDER BY id`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Line
	for rows.Next() {
		var x Line
		if err := rows.Scan(&x.ID, &x.T, &x.Level, &x.Cat, &x.Src, &x.Text, &x.Ref); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// TrimLines forgets entries older than a moment in milliseconds.
func (s *Store) TrimLines(before int64) error {
	return s.exec(`DELETE FROM log WHERE t < ?`, before)
}

// Store wraps the SQLite database. Readers carry on while somebody writes, but
// writers have to take turns. SQLite does not keep them in order, so one with
// bad luck could wait until it gave up and lost what it had; the lock does.
type Store struct {
	db   *sql.DB
	turn sync.Mutex
}

func (s *Store) exec(query string, args ...any) error {
	s.turn.Lock()
	defer s.turn.Unlock()
	_, err := s.db.Exec(query, args...)
	return err
}

// Open creates or opens the database at path.
func Open(path string) (*Store, error) {
	// The path is part of an address, where some characters have a meaning.
	dsn := "file:" + strings.NewReplacer("\\", "/", "%", "%25", "#", "%23", "?", "%3f").Replace(path) +
		"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(8000)&_pragma=temp_store(MEMORY)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("opening database: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Damaged tells a broken file from one that is only locked or out of reach.
func Damaged(err error) bool {
	e := (*sqlite.Error)(nil)
	return errors.As(err, &e) && (e.Code()&0xff == lib.SQLITE_CORRUPT || e.Code()&0xff == lib.SQLITE_NOTADB)
}

// SetAside renames a damaged record, so that a new one can begin. The files
// are kept, because the past reports in them cannot be downloaded again.
func SetAside(path string, now time.Time) (string, error) {
	to := path + ".damaged-" + now.Format("20060102-150405")
	if err := os.Rename(path, to); err != nil {
		return "", err
	}
	for _, tail := range []string{"-wal", "-shm"} {
		if err := os.Rename(path+tail, to+tail); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return to, nil
}

func (s *Store) tx(fn func(*sql.Tx) error) error {
	s.turn.Lock()
	defer s.turn.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// PutEvents inserts or replaces raw reports.
func (s *Store) PutEvents(events []*model.Event) error {
	if len(events) == 0 {
		return nil
	}
	return s.tx(func(tx *sql.Tx) error {
		st, err := tx.Prepare(`INSERT INTO events(id,kind,t0,t1,body) VALUES(?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET t0=excluded.t0, t1=excluded.t1, body=excluded.body`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, e := range events {
			b, err := json.Marshal(e)
			if err != nil {
				return fmt.Errorf("event %s: %w", e.ID, err)
			}
			if _, err := st.Exec(e.ID, string(e.Kind), e.T0, e.T1, string(b)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Events loads every report still active at or after since.
func (s *Store) Events(ctx context.Context, since int64) ([]*model.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM events WHERE t1 >= ?`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Event
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		e := new(model.Event)
		if json.Unmarshal([]byte(raw), e) == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// PutSamples stores measurements; a revised value replaces the old one.
func (s *Store) PutSamples(samples []model.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	return s.tx(func(tx *sql.Tx) error {
		st, err := tx.Prepare(`INSERT INTO samples(series,t,v) VALUES(?,?,?) ON CONFLICT(series,t) DO UPDATE SET v=excluded.v`)
		if err != nil {
			return err
		}
		defer st.Close()
		for _, m := range samples {
			if !m.Valid() {
				continue
			}
			if _, err := st.Exec(m.Series, m.T, m.V); err != nil {
				return err
			}
		}
		return nil
	})
}

// Point is one reading of a series.
type Point struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

// Series reads one time series, oldest first.
func (s *Store) Series(ctx context.Context, name string, from, to int64) ([]Point, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t,v FROM samples WHERE series=? AND t BETWEEN ? AND ? ORDER BY t`, name, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Point{}
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.T, &p.V); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetKV stores a named blob with its time.
func (s *Store) SetKV(k string, at int64, v []byte) error {
	return s.exec(`INSERT INTO kv(k,at,v) VALUES(?,?,?) ON CONFLICT(k) DO UPDATE SET at=excluded.at, v=excluded.v`, k, at, v)
}

// GetKV reads a named blob; a missing key returns nil and zero.
func (s *Store) GetKV(k string) ([]byte, int64, error) {
	var v []byte
	var at int64
	err := s.db.QueryRow(`SELECT v,at FROM kv WHERE k=?`, k).Scan(&v, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	return v, at, err
}

// PutReport files a daily situation report.
func (s *Store) PutReport(day string, at int64, body []byte) error {
	return s.exec(`INSERT INTO reports(day,at,body) VALUES(?,?,?) ON CONFLICT(day) DO UPDATE SET at=excluded.at, body=excluded.body`, day, at, string(body))
}

// Report reads the report for a day, or the latest one when day is empty.
func (s *Store) Report(day string) ([]byte, error) {
	q, args := `SELECT body FROM reports ORDER BY day DESC LIMIT 1`, []any{}
	if day != "" {
		q, args = `SELECT body FROM reports WHERE day=?`, []any{day}
	}
	var b string
	err := s.db.QueryRow(q, args...).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return []byte(b), err
}

// ReportDays lists the days that have a report, newest first.
func (s *Store) ReportDays() ([]string, error) {
	rows, err := s.db.Query(`SELECT day FROM reports ORDER BY day DESC LIMIT 120`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Prune drops detail nobody will look at again: raw events after keepDays and
// minute-level samples after ninety days.
func (s *Store) Prune(now time.Time, keepDays int) error {
	if err := s.exec(`DELETE FROM events WHERE t1 < ?`, now.AddDate(0, 0, -keepDays).Unix()); err != nil {
		return err
	}
	return s.exec(`DELETE FROM samples WHERE t < ? AND series NOT IN ('kp','dst')`, now.AddDate(0, 0, -90).Unix())
}
