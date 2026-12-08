package main

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
)

// TemplateMap sagt, welche Zellen einer eigenen Excel-Vorlage befüllt werden.
// Leere Felder bleiben unbefüllt.
type TemplateMap struct {
	Company  string `json:"company"`  // Zelle, z. B. "E3"
	Name     string `json:"name"`     // Zelle
	PersNr   string `json:"persNr"`   // Zelle
	Month    string `json:"month"`    // Zelle, erhält den Monatsersten als Datum
	FirstRow int    `json:"firstRow"` // Zeile des 1. Kalendertags; es folgen 31 Zeilen
	Day      string `json:"day"`      // Spalte, z. B. "B"
	Start    string `json:"start"`    // Spalte
	End      string `json:"end"`      // Spalte
	Duration string `json:"duration"` // Spalte
	Code     string `json:"code"`     // Spalte für Kürzel
	Remark   string `json:"remark"`   // Spalte für Bemerkungen
	Sum      string `json:"sum"`      // Zelle
	Note     string `json:"note"`     // Zelle für den Hinweis zur Unterschrift
}

// DATEVTemplateMap ist der Aufbau der verbreiteten DATEV-Vorlage
// „Dokumentation der täglichen Arbeitszeit“.
func DATEVTemplateMap() TemplateMap {
	return TemplateMap{
		Company: "E3", Name: "E5", PersNr: "E7", Month: "H7", FirstRow: 11,
		Day: "B", Start: "C", End: "E", Duration: "F", Code: "G", Remark: "H", Sum: "F43", Note: "B44",
	}
}

// Validate prüft Zellen und Spalten; die Meldung nennt das betroffene Feld.
func (m TemplateMap) Validate() error {
	cells := []struct{ label, ref string }{{"Firma", m.Company}, {"Name", m.Name}, {"Personalnummer", m.PersNr}, {"Monat", m.Month}, {"Summe", m.Sum}, {"Hinweis", m.Note}}
	for _, c := range cells {
		if c.ref != "" {
			if _, _, err := excelize.CellNameToCoordinates(c.ref); err != nil {
				return fmt.Errorf("%s: „%s“ ist keine Zelle (z. B. E5)", c.label, c.ref)
			}
		}
	}
	cols := []struct{ label, ref string }{{"Tag", m.Day}, {"Beginn", m.Start}, {"Ende", m.End}, {"Dauer", m.Duration}, {"Kürzel", m.Code}, {"Bemerkung", m.Remark}}
	anyCol := false
	for _, c := range cols {
		if c.ref != "" {
			anyCol = true
			if _, err := excelize.ColumnNameToNumber(c.ref); err != nil {
				return fmt.Errorf("%s: „%s“ ist keine Spalte (z. B. C)", c.label, c.ref)
			}
		}
	}
	if anyCol && m.FirstRow < 1 {
		return fmt.Errorf("Erste Zeile der Tage fehlt")
	}
	return nil
}

// BuildSheet füllt eine eigene Vorlage mit festen Werten statt Formeln,
// damit der Zettel auch in Vorschauen (Quick Look, Explorer) und beim Drucken stimmt.
func BuildSheet(template []byte, m TemplateMap, s SheetRequest) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	rows, total, err := sheetRows(s)
	if err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(template))
	if err != nil {
		return nil, fmt.Errorf("Vorlage: %w", err)
	}
	defer f.Close()
	sheet := f.GetSheetName(0)

	// set ersetzt auch Formeln der Vorlage; leere Zelladressen werden übersprungen.
	set := func(cell string, v any) {
		if err != nil || cell == "" {
			return
		}
		if err = f.SetCellFormula(sheet, cell, ""); err == nil {
			err = f.SetCellValue(sheet, cell, v)
		}
	}
	at := func(col string, row int) string {
		if col == "" {
			return ""
		}
		return fmt.Sprintf("%s%d", col, row)
	}

	if s.Company != "" {
		set(m.Company, s.Company)
	}
	set(m.Name, s.Name)
	set(m.PersNr, s.PersNr)
	set(m.Month, time.Date(s.Year, time.Month(s.Month), 1, 0, 0, 0, 0, time.UTC))
	if m.FirstRow > 0 {
		// Manche Vorlagen (DATEV) haben eine 32. Zeile mit Formel, die sonst „0“ zeigt. Vor dem
		// Befüllen merken: Danach ist die Formel weg, der alte Wert aber noch da.
		var extra []string
		for _, col := range []string{m.Day, m.Duration} {
			if c := at(col, m.FirstRow+31); c != "" {
				if formula, _ := f.GetCellFormula(sheet, c); formula != "" {
					extra = append(extra, c)
				}
			}
		}
		timeStyle, _ := f.GetCellStyle(sheet, at(m.Start, m.FirstRow))
		for i, r := range rows {
			row := m.FirstRow + i
			for _, col := range []string{m.Start, m.End, m.Duration} {
				// In der DATEV-Vorlage fehlt einzelnen Zellen das Zeitformat (z. B. E22).
				if c := at(col, row); c != "" && err == nil {
					if st, _ := f.GetCellStyle(sheet, c); st == 0 && timeStyle != 0 {
						err = f.SetCellStyle(sheet, c, c, timeStyle)
					}
				}
			}
			set(at(m.Day, row), r.Label)
			set(at(m.Start, row), r.Start)
			set(at(m.End, row), r.End)
			set(at(m.Duration, row), r.Duration)
			set(at(m.Code, row), r.Code)
			remark := r.Note
			if r.Break != "" {
				if remark != "" {
					remark = " · " + remark
				}
				remark = "Pause " + r.Break + remark
			}
			set(at(m.Remark, row), remark)
		}
		for _, c := range extra {
			set(c, "")
		}
	}
	set(m.Sum, clock(total))
	set(m.Note, noteLine)
	if err != nil {
		return nil, err
	}
	// Die Rechentabelle der DATEV-Vorlage diente nur den jetzt ersetzten Formeln.
	if idx, _ := f.GetSheetIndex("Rechentabelle"); idx >= 0 {
		if err := f.DeleteSheet("Rechentabelle"); err != nil {
			return nil, err
		}
	}
	f.SetActiveSheet(0)
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DetectTemplateMap schlägt eine Zuordnung anhand der Beschriftungen in der Vorlage vor.
// Nicht gefundene Felder bleiben leer.
func DetectTemplateMap(template []byte) (TemplateMap, error) {
	var m TemplateMap
	f, err := excelize.OpenReader(bytes.NewReader(template))
	if err != nil {
		return m, fmt.Errorf("Vorlage: %w", err)
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return m, err
	}
	merged, _ := f.GetMergeCells(sheet)
	mergeStart, covered := map[string]bool{}, map[string]bool{}
	for _, mc := range merged {
		mergeStart[mc.GetStartAxis()] = true
		c1, r1, _ := excelize.CellNameToCoordinates(mc.GetStartAxis())
		c2, r2, _ := excelize.CellNameToCoordinates(mc.GetEndAxis())
		for r := r1; r <= r2; r++ {
			for c := c1; c <= c2; c++ {
				if n, _ := excelize.CoordinatesToCellName(c, r); n != mc.GetStartAxis() {
					covered[n] = true
				}
			}
		}
	}
	hasBorder := func(cell string) bool {
		id, err := f.GetCellStyle(sheet, cell)
		if err != nil || id == 0 {
			return false
		}
		st, err := f.GetStyle(id)
		return err == nil && len(st.Border) > 0
	}
	value := func(r, c int) string {
		if r < len(rows) && c < len(rows[r]) {
			return strings.TrimSpace(rows[r][c])
		}
		return ""
	}
	name := func(r, c int) string { n, _ := excelize.CoordinatesToCellName(c+1, r+1); return n }
	// Wertefeld rechts neben einer Beschriftung: die erste umrandete oder verbundene Zelle,
	// die keine weitere Beschriftung ist (darf vorausgefüllt sein, z. B. die Firma).
	fieldRight := func(r, c int) string {
		for cc := c + 1; cc <= c+8; cc++ {
			cell, v := name(r, cc), value(r, cc)
			if covered[cell] || strings.HasSuffix(v, ":") {
				continue
			}
			if mergeStart[cell] || (v == "" && hasBorder(cell)) {
				return cell
			}
		}
		return name(r, c+1)
	}
	col := func(c int) string { n, _ := excelize.ColumnNumberToName(c + 1); return n }

	headerRow := -1
	for r, cells := range rows {
		for c := range cells {
			if strings.HasPrefix(value(r, c), "(") {
				continue // Untertitel wie „(Uhrzeit)“ oder „(Summe)“
			}
			switch label := normLabel(value(r, c)); {
			case m.Company == "" && (label == "firma" || label == "betrieb" || label == "arbeitgeber"):
				m.Company = fieldRight(r, c)
			case m.Name == "" && strings.HasPrefix(label, "name"):
				m.Name = fieldRight(r, c)
			case m.PersNr == "" && (strings.HasPrefix(label, "persnr") || strings.HasPrefix(label, "personalnummer")):
				m.PersNr = fieldRight(r, c)
			case m.Month == "" && (strings.HasPrefix(label, "monat") || label == "zeitraum"):
				m.Month = fieldRight(r, c)
			case m.Start == "" && label == "beginn":
				m.Start, headerRow = col(c), r
			case m.End == "" && label == "ende":
				m.End = col(c)
			case m.Duration == "" && (label == "dauer" || label == "stunden"):
				m.Duration = col(c)
			case m.Code == "" && (label == "*" || label == "kürzel" || label == "kuerzel"):
				m.Code = col(c)
			case m.Remark == "" && strings.HasPrefix(label, "bemerkung"):
				m.Remark = col(c)
			case m.Day == "" && (strings.HasPrefix(label, "kalendertag") || strings.HasPrefix(label, "kalender") || label == "tag" || label == "datum"):
				m.Day = col(c)
			case m.Sum == "" && (label == "summe" || label == "gesamt"):
				m.Sum = name(r, c+1)
				if m.Day != "" {
					m.Note = m.Day + fmt.Sprint(r+2)
				}
			}
		}
	}
	// Erste Tageszeile: unter der Kopfzeile die erste Zeile ohne Text in der Beginn-Spalte.
	if headerRow >= 0 && m.Start != "" {
		startCol, _ := excelize.ColumnNameToNumber(m.Start)
		for r := headerRow + 1; r < headerRow+6; r++ {
			if value(r, startCol-1) == "" {
				m.FirstRow = r + 1
				break
			}
		}
	}
	return m, nil
}

// normLabel macht aus „Pers.-Nr.:“ ein vergleichbares „persnr“.
func normLabel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '*' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
