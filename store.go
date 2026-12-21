package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

// Der Zustand, wie ihn die Oberfläche lädt und speichert.
type State struct {
	Version      int                                    `json:"version"`
	Company      string                                 `json:"company"`
	Logo         string                                 `json:"logo"` // PNG als data-URL, "" = keins
	OutputDir    string                                 `json:"outputDir"`
	TemplatePath string                                 `json:"templatePath"`
	TemplateMap  *TemplateMap                           `json:"templateMap"`
	UpdateCheck  bool                                   `json:"updateCheck"`
	People       []Person                               `json:"people"`
	Entries      map[string]map[string]map[string]Entry `json:"entries"` // Person → "2027-01" → Tag → Eintrag
}

type Person struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	PersNr  string   `json:"persNr"`
	Periods []Period `json:"periods"`
}

type Period struct {
	From       string             `json:"from"` // "2027-04" oder "0000-01" (von Anfang an)
	Days       map[string]DayTime `json:"days"` // Wochentag "0" (So) bis "6"
	Mode       string             `json:"mode"` // "monat" oder "fest"
	MonthHours float64            `json:"monthHours"`
	Step       int                `json:"step"`
	Wage       *float64           `json:"wage"`
}

type DayTime struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type Entry struct {
	Start        string `json:"start"`
	End          string `json:"end"`
	BreakMinutes int    `json:"breakMinutes,omitempty"`
	Code         string `json:"code"`
	Note         string `json:"note"`
	ChangedAt    string `json:"changedAt,omitempty"` // vom Speicher gesetzt
}

func (e Entry) sameContent(o Entry) bool {
	return e.Start == o.Start && e.End == o.End && e.BreakMinutes == o.BreakMinutes && e.Code == o.Code && e.Note == o.Note
}

const schema = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS people (
	id TEXT PRIMARY KEY, name TEXT NOT NULL, pers_nr TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS periods (
	person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
	valid_from TEXT NOT NULL, mode TEXT NOT NULL, month_hours REAL NOT NULL, step INTEGER NOT NULL, wage REAL,
	PRIMARY KEY (person_id, valid_from)
);
CREATE TABLE IF NOT EXISTS period_days (
	person_id TEXT NOT NULL, valid_from TEXT NOT NULL, weekday INTEGER NOT NULL,
	start_time TEXT NOT NULL, end_time TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (person_id, valid_from, weekday),
	FOREIGN KEY (person_id, valid_from) REFERENCES periods(person_id, valid_from) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS entries (
	person_id TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
	month TEXT NOT NULL, day INTEGER NOT NULL,
	start_time TEXT NOT NULL DEFAULT '', end_time TEXT NOT NULL DEFAULT '',
	break_minutes INTEGER NOT NULL DEFAULT 0,
	code TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', changed_at TEXT NOT NULL,
	PRIMARY KEY (person_id, month, day)
);
-- Jede Änderung an einem Tag, nachvollziehbar auch nach dem Löschen einer Person.
CREATE TABLE IF NOT EXISTS entry_log (
	id INTEGER PRIMARY KEY, at TEXT NOT NULL, person_id TEXT NOT NULL, person_name TEXT NOT NULL,
	month TEXT NOT NULL, day INTEGER NOT NULL, before TEXT, after TEXT
);
`

type Store struct {
	db  *sql.DB
	now func() time.Time
}

func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("Datenbank: %w", err)
	}
	// Ältere Datenbanken behalten alle Einträge und bekommen 0 Minuten Pause.
	var breakColumn int
	err = db.QueryRow(`SELECT count(*) FROM pragma_table_info('entries') WHERE name = 'break_minutes'`).Scan(&breakColumn)
	if err == nil && breakColumn == 0 {
		_, err = db.Exec(`ALTER TABLE entries ADD COLUMN break_minutes INTEGER NOT NULL DEFAULT 0`)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("Pausenfeld in der Datenbank: %w", err)
	}
	return &Store{db: db, now: time.Now}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Empty() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT (SELECT count(*) FROM meta) + (SELECT count(*) FROM people)`).Scan(&n)
	return n == 0, err
}

func (s *Store) Load() (State, error) {
	st := State{Version: 2, UpdateCheck: true, People: []Person{}, Entries: map[string]map[string]map[string]Entry{}}
	rows, err := s.db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return st, err
		}
		switch k {
		case "company":
			st.Company = v
		case "logo":
			st.Logo = v
		case "outputDir":
			st.OutputDir = v
		case "templatePath":
			st.TemplatePath = v
		case "templateMap":
			if v != "" {
				var m TemplateMap
				if json.Unmarshal([]byte(v), &m) == nil {
					st.TemplateMap = &m
				}
			}
		case "updateCheck":
			st.UpdateCheck = v == "1"
		}
	}
	rows.Close()

	byID := map[string]*Person{}
	rows, err = s.db.Query(`SELECT id, name, pers_nr FROM people ORDER BY position`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.PersNr); err != nil {
			rows.Close()
			return st, err
		}
		p.Periods = []Period{}
		st.People = append(st.People, p)
	}
	rows.Close()
	for i := range st.People {
		byID[st.People[i].ID] = &st.People[i]
	}

	rows, err = s.db.Query(`SELECT person_id, valid_from, mode, month_hours, step, wage FROM periods ORDER BY person_id, valid_from`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var pid string
		var pe Period
		var wage sql.NullFloat64
		if err := rows.Scan(&pid, &pe.From, &pe.Mode, &pe.MonthHours, &pe.Step, &wage); err != nil {
			rows.Close()
			return st, err
		}
		if wage.Valid {
			pe.Wage = &wage.Float64
		}
		pe.Days = map[string]DayTime{}
		if p := byID[pid]; p != nil {
			p.Periods = append(p.Periods, pe)
		}
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT person_id, valid_from, weekday, start_time, end_time FROM period_days`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var pid, from string
		var wd int
		var d DayTime
		if err := rows.Scan(&pid, &from, &wd, &d.Start, &d.End); err != nil {
			rows.Close()
			return st, err
		}
		if p := byID[pid]; p != nil {
			for i := range p.Periods {
				if p.Periods[i].From == from {
					p.Periods[i].Days[strconv.Itoa(wd)] = d
				}
			}
		}
	}
	rows.Close()

	all, err := s.entries()
	if err != nil {
		return st, err
	}
	for k, e := range all {
		months := st.Entries[k.person]
		if months == nil {
			months = map[string]map[string]Entry{}
			st.Entries[k.person] = months
		}
		if months[k.month] == nil {
			months[k.month] = map[string]Entry{}
		}
		months[k.month][strconv.Itoa(k.day)] = e
	}
	return st, nil
}

type entryKey struct {
	person, month string
	day           int
}

func (s *Store) entries() (map[entryKey]Entry, error) {
	out := map[entryKey]Entry{}
	rows, err := s.db.Query(`SELECT person_id, month, day, start_time, end_time, break_minutes, code, note, changed_at FROM entries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k entryKey
		var e Entry
		if err := rows.Scan(&k.person, &k.month, &k.day, &e.Start, &e.End, &e.BreakMinutes, &e.Code, &e.Note, &e.ChangedAt); err != nil {
			return nil, err
		}
		out[k] = e
	}
	return out, rows.Err()
}

// Save übernimmt den ganzen Zustand in einer Transaktion. Geänderte Tage bekommen einen
// Zeitstempel und einen Protokolleintrag; unveränderte bleiben, wie sie sind.
func (s *Store) Save(st State) (err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	now := s.now().Format(time.RFC3339)
	updateCheck := "0"
	if st.UpdateCheck {
		updateCheck = "1"
	}
	templateMap := ""
	if st.TemplateMap != nil {
		b, _ := json.Marshal(st.TemplateMap)
		templateMap = string(b)
	}
	for k, v := range map[string]string{"company": st.Company, "logo": st.Logo, "outputDir": st.OutputDir, "templatePath": st.TemplatePath, "templateMap": templateMap, "updateCheck": updateCheck} {
		if _, err = tx.Exec(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return err
		}
	}

	names := map[string]string{}
	keep := map[string]bool{}
	for i, p := range st.People {
		if p.ID == "" {
			return errors.New("Person ohne ID")
		}
		names[p.ID], keep[p.ID] = p.Name, true
		if _, err = tx.Exec(`INSERT INTO people(id, name, pers_nr, position) VALUES(?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET name = excluded.name, pers_nr = excluded.pers_nr, position = excluded.position`,
			p.ID, p.Name, p.PersNr, i); err != nil {
			return err
		}
		// Zeiträume sind klein und haben kein Protokoll: einfach neu schreiben.
		if _, err = tx.Exec(`DELETE FROM periods WHERE person_id = ?`, p.ID); err != nil {
			return err
		}
		for _, pe := range p.Periods {
			if _, err = tx.Exec(`INSERT INTO periods(person_id, valid_from, mode, month_hours, step, wage) VALUES(?, ?, ?, ?, ?, ?)`,
				p.ID, pe.From, pe.Mode, pe.MonthHours, pe.Step, pe.Wage); err != nil {
				return err
			}
			for wd, d := range pe.Days {
				n, convErr := strconv.Atoi(wd)
				if convErr != nil || n < 0 || n > 6 {
					return fmt.Errorf("Wochentag %q ungültig", wd)
				}
				if _, err = tx.Exec(`INSERT INTO period_days(person_id, valid_from, weekday, start_time, end_time) VALUES(?, ?, ?, ?, ?)`,
					p.ID, pe.From, n, d.Start, d.End); err != nil {
					return err
				}
			}
		}
	}

	old, err := s.entriesTx(tx)
	if err != nil {
		return err
	}
	next := map[entryKey]Entry{}
	for pid, months := range st.Entries {
		if !keep[pid] {
			continue
		}
		for month, days := range months {
			for dayStr, e := range days {
				day, convErr := strconv.Atoi(dayStr)
				if convErr != nil {
					return fmt.Errorf("Tag %q ungültig", dayStr)
				}
				if e.BreakMinutes != 0 {
					start, startErr := time.Parse("15:04", e.Start)
					end, endErr := time.Parse("15:04", e.End)
					if e.BreakMinutes < 0 || startErr != nil || endErr != nil || e.BreakMinutes >= int(end.Sub(start)/time.Minute) {
						return fmt.Errorf("Tag %d: Pause muss kürzer als die Zeit zwischen Beginn und Ende sein", day)
					}
				}
				next[entryKey{pid, month, day}] = e
			}
		}
	}
	oldNames := map[string]string{}
	if rows, qerr := tx.Query(`SELECT id, name FROM people`); qerr == nil {
		for rows.Next() {
			var id, name string
			rows.Scan(&id, &name)
			oldNames[id] = name
		}
		rows.Close()
	}
	logChange := func(k entryKey, before, after *Entry) error {
		name := names[k.person]
		if name == "" {
			name = oldNames[k.person]
		}
		_, err := tx.Exec(`INSERT INTO entry_log(at, person_id, person_name, month, day, before, after) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			now, k.person, name, k.month, k.day, entryJSON(before), entryJSON(after))
		return err
	}
	for _, k := range sortedKeys(old, next) {
		before, hadBefore := old[k]
		after, hasAfter := next[k]
		switch {
		case hadBefore && !hasAfter:
			if _, err = tx.Exec(`DELETE FROM entries WHERE person_id = ? AND month = ? AND day = ?`, k.person, k.month, k.day); err != nil {
				return err
			}
			err = logChange(k, &before, nil)
		case !hadBefore && hasAfter:
			if _, err = tx.Exec(`INSERT INTO entries(person_id, month, day, start_time, end_time, break_minutes, code, note, changed_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				k.person, k.month, k.day, after.Start, after.End, after.BreakMinutes, after.Code, after.Note, now); err != nil {
				return err
			}
			err = logChange(k, nil, &after)
		case !before.sameContent(after):
			if _, err = tx.Exec(`UPDATE entries SET start_time = ?, end_time = ?, break_minutes = ?, code = ?, note = ?, changed_at = ? WHERE person_id = ? AND month = ? AND day = ?`,
				after.Start, after.End, after.BreakMinutes, after.Code, after.Note, now, k.person, k.month, k.day); err != nil {
				return err
			}
			err = logChange(k, &before, &after)
		}
		if err != nil {
			return err
		}
	}

	rows, err := tx.Query(`SELECT id FROM people`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		if !keep[id] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	for _, id := range gone {
		if _, err = tx.Exec(`DELETE FROM people WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) entriesTx(tx *sql.Tx) (map[entryKey]Entry, error) {
	out := map[entryKey]Entry{}
	rows, err := tx.Query(`SELECT person_id, month, day, start_time, end_time, break_minutes, code, note, changed_at FROM entries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k entryKey
		var e Entry
		if err := rows.Scan(&k.person, &k.month, &k.day, &e.Start, &e.End, &e.BreakMinutes, &e.Code, &e.Note, &e.ChangedAt); err != nil {
			return nil, err
		}
		out[k] = e
	}
	return out, rows.Err()
}

func sortedKeys(maps ...map[entryKey]Entry) []entryKey {
	seen := map[entryKey]bool{}
	var keys []entryKey
	for _, m := range maps {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.person != b.person {
			return a.person < b.person
		}
		if a.month != b.month {
			return a.month < b.month
		}
		return a.day < b.day
	})
	return keys
}

func entryJSON(e *Entry) any {
	if e == nil {
		return nil
	}
	c := *e
	c.ChangedAt = ""
	b, _ := json.Marshal(c)
	return string(b)
}

type LogEntry struct {
	At     string `json:"at"`
	Before *Entry `json:"before"`
	After  *Entry `json:"after"`
}

// History liefert die Änderungen eines Tages, älteste zuerst.
func (s *Store) History(personID, month string, day int) ([]LogEntry, error) {
	rows, err := s.db.Query(`SELECT at, before, after FROM entry_log WHERE person_id = ? AND month = ? AND day = ? ORDER BY id`, personID, month, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LogEntry{}
	for rows.Next() {
		var l LogEntry
		var before, after sql.NullString
		if err := rows.Scan(&l.At, &before, &after); err != nil {
			return nil, err
		}
		for _, x := range []struct {
			src sql.NullString
			dst **Entry
		}{{before, &l.Before}, {after, &l.After}} {
			if x.src.Valid {
				var e Entry
				if json.Unmarshal([]byte(x.src.String), &e) == nil {
					*x.dst = &e
				}
			}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
