package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testState() State {
	wage := 15.0
	return State{
		Version: 2, Company: "Beispiel GmbH", UpdateCheck: true,
		People: []Person{
			{ID: "a", Name: "Erika Muster", PersNr: "7", Periods: []Period{
				{From: "0000-01", Mode: "monat", MonthHours: 37, Step: 30, Wage: &wage, Days: map[string]DayTime{"1": {Start: "09:00"}, "6": {Start: "08:00"}}},
				{From: "2027-04", Mode: "fest", Step: 30, Days: map[string]DayTime{"1": {Start: "09:00", End: "11:00"}}},
			}},
			{ID: "b", Name: "Hanna Beispiel", Periods: []Period{{From: "0000-01", Mode: "monat", MonthHours: 22, Step: 60, Days: map[string]DayTime{"5": {Start: "09:00"}}}}},
		},
		Entries: map[string]map[string]map[string]Entry{
			"a": {"2027-01": {"4": {Code: "K"}, "5": {Start: "09:00", End: "12:30", Note: "Wäsche"}}},
		},
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestStoreRoundtrip(t *testing.T) {
	s := openTestStore(t)
	if empty, _ := s.Empty(); !empty {
		t.Fatal("new store should be empty")
	}
	if err := s.Save(testState()); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Company != "Beispiel GmbH" || !got.UpdateCheck || len(got.People) != 2 || got.People[0].Name != "Erika Muster" {
		t.Fatalf("meta/people: %+v", got)
	}
	a := got.People[0]
	if len(a.Periods) != 2 || a.Periods[0].Days["6"].Start != "08:00" || a.Periods[1].Days["1"].End != "11:00" || *a.Periods[0].Wage != 15 || a.Periods[1].Wage != nil {
		t.Fatalf("periods: %+v", a.Periods)
	}
	e := got.Entries["a"]["2027-01"]["5"]
	if e.Note != "Wäsche" || e.End != "12:30" || e.ChangedAt == "" {
		t.Fatalf("entry: %+v", e)
	}
}

func TestStoreLogsOnlyRealChanges(t *testing.T) {
	s := openTestStore(t)
	clock := time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	st := testState()
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	// Unverändert speichern: kein neuer Zeitstempel, kein Protokoll
	clock = clock.Add(time.Hour)
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.Load()
	if got := loaded.Entries["a"]["2027-01"]["5"].ChangedAt; got != "2027-01-05T10:00:00Z" {
		t.Fatalf("unchanged entry got new timestamp %s", got)
	}
	// Ändern und löschen
	st.Entries["a"]["2027-01"]["5"] = Entry{Start: "09:00", End: "13:00", Note: "Wäsche"}
	delete(st.Entries["a"]["2027-01"], "4")
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	h, _ := s.History("a", "2027-01", 5)
	if len(h) != 2 || h[0].Before != nil || h[1].Before.End != "12:30" || h[1].After.End != "13:00" || h[1].At != "2027-01-05T11:00:00Z" {
		t.Fatalf("history day 5: %+v", h)
	}
	h4, _ := s.History("a", "2027-01", 4)
	if len(h4) != 2 || h4[1].After != nil || h4[1].Before.Code != "K" {
		t.Fatalf("history day 4: %+v", h4)
	}
}

func TestStoreDeletePersonKeepsLog(t *testing.T) {
	s := openTestStore(t)
	st := testState()
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	st.People = st.People[1:]
	delete(st.Entries, "a")
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.Load()
	if len(loaded.People) != 1 || len(loaded.Entries) != 0 {
		t.Fatalf("%+v", loaded)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM periods WHERE person_id = 'a'`).Scan(&n)
	if n != 0 {
		t.Fatal("periods of deleted person remain")
	}
	if h, _ := s.History("a", "2027-01", 5); len(h) != 2 || h[1].After != nil {
		t.Fatalf("log should keep deletion: %+v", h)
	}
}

func TestAppMigratesLegacyJSON(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"version":1,"people":[{"id":"x","name":"Alt","weekdays":[1],"start":"09:00","monthHours":10}]}`
	os.WriteFile(filepath.Join(dir, legacyFile), []byte(legacy), 0o644)
	app := &App{dataDir: dir}
	raw, err := app.LoadSettings()
	if err != nil || raw != legacy {
		t.Fatalf("first load should return legacy JSON: %q %v", raw, err)
	}
	// Die Oberfläche normalisiert und speichert
	b, _ := json.Marshal(State{Version: 2, People: []Person{{ID: "x", Name: "Alt", Periods: []Period{{From: "0000-01", Mode: "monat", MonthHours: 10, Step: 30, Days: map[string]DayTime{"1": {Start: "09:00"}}}}}}})
	fresh, err := app.SaveSettings(string(b))
	if err != nil {
		t.Fatal(err)
	}
	var st State
	json.Unmarshal([]byte(fresh), &st)
	if len(st.People) != 1 || st.People[0].Periods[0].Days["1"].Start != "09:00" {
		t.Fatalf("%s", fresh)
	}
	if _, err := os.Stat(filepath.Join(dir, legacyFile+".übernommen")); err != nil {
		t.Fatal("legacy file should be renamed")
	}
	if _, err := app.SaveSettings("{nope"); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}
