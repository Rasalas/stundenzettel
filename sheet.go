package main

import (
	"fmt"
	"time"
)

const noteLine = "Zeiten laut Dienstplan bzw. korrigiert. Mit der Unterschrift werden die tatsächlichen Zeiten bestätigt."

var weekdayShort = [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}

// Kürzel für die Spalte „*“.
var codeNames = map[string]string{
	"K": "Krank", "U": "Urlaub", "UU": "unbezahlter Urlaub", "F": "Feiertag", "SA": "stundenweise abwesend", "SU": "stundenweise Urlaub",
}

type SheetDay struct {
	Day          int  `json:"day"`
	Start        *int `json:"start"` // Minuten seit Mitternacht, nil = keine Zeit
	End          *int `json:"end"`
	BreakMinutes int  `json:"breakMinutes,omitempty"`
	// Bezahlt, aber nicht gearbeitet (Krank, Urlaub, Feiertag); zählt nie als Arbeitszeit.
	CreditMinutes int    `json:"creditMinutes,omitempty"`
	Code          string `json:"code"`
	Note          string `json:"note"`
}

type SheetRequest struct {
	Company string     `json:"company"`
	Name    string     `json:"name"`
	PersNr  string     `json:"persNr"`
	Year    int        `json:"year"`
	Month   int        `json:"month"`
	Days    []SheetDay `json:"days"`
}

// sheetRow ist eine Zeile des Zettels, fertig formatiert; leer für Tage nach Monatsende.
type sheetRow struct {
	Label, Start, End, Duration, Break, Credit, Code, Note string
	Weekend                                                bool
}

func clock(min int) string { return fmt.Sprintf("%d:%02d", min/60, min%60) }

// sheetRows prüft die Anfrage und liefert 31 Zeilen sowie die Summe in Minuten.
func sheetRows(s SheetRequest) ([31]sheetRow, int, error) {
	var rows [31]sheetRow
	if s.Month < 1 || s.Month > 12 {
		return rows, 0, fmt.Errorf("Monat %d ungültig", s.Month)
	}
	first := time.Date(s.Year, time.Month(s.Month), 1, 0, 0, 0, 0, time.UTC)
	daysInMonth := first.AddDate(0, 1, -1).Day()
	for day := 1; day <= daysInMonth; day++ {
		wd := first.AddDate(0, 0, day-1).Weekday()
		rows[day-1] = sheetRow{Label: fmt.Sprintf("%s, %02d", weekdayShort[wd], day), Weekend: wd == time.Saturday || wd == time.Sunday}
	}
	total := 0
	for _, d := range s.Days {
		if d.Day < 1 || d.Day > daysInMonth {
			return rows, 0, fmt.Errorf("Tag %d gibt es im Monat nicht", d.Day)
		}
		if (d.Start == nil) != (d.End == nil) || (d.Start != nil && (*d.Start < 0 || *d.End <= *d.Start || *d.End >= 24*60)) {
			return rows, 0, fmt.Errorf("Tag %d: Zeiten ungültig", d.Day)
		}
		if _, ok := codeNames[d.Code]; d.Code != "" && !ok {
			return rows, 0, fmt.Errorf("Tag %d: Kürzel %q unbekannt", d.Day, d.Code)
		}
		if d.BreakMinutes < 0 || (d.BreakMinutes > 0 && (d.Start == nil || d.BreakMinutes >= *d.End-*d.Start)) {
			return rows, 0, fmt.Errorf("Tag %d: Pause muss kürzer als die Zeit zwischen Beginn und Ende sein", d.Day)
		}
		if d.CreditMinutes < 0 || d.CreditMinutes >= 24*60 {
			return rows, 0, fmt.Errorf("Tag %d: bezahlte Zeit ungültig", d.Day)
		}
		r := &rows[d.Day-1]
		if d.Start != nil {
			worked := *d.End - *d.Start - d.BreakMinutes
			r.Start, r.End, r.Duration = clock(*d.Start), clock(*d.End), clock(worked)
			total += worked
		}
		r.Code, r.Note = d.Code, d.Note
		if d.CreditMinutes > 0 {
			r.Credit = "(" + clock(d.CreditMinutes) + ")"
		}
		if d.BreakMinutes > 0 {
			r.Break = fmt.Sprintf("%d Min.", d.BreakMinutes)
		}
	}
	return rows, total, nil
}
