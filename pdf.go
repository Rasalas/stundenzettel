package main

import (
	"bytes"
	"fmt"

	"github.com/go-pdf/fpdf"
)

var monthNames = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// BuildPDF erzeugt den Zettel zum Ausdrucken, im Aufbau wie das eingebaute Blatt.
func BuildPDF(s SheetRequest) ([]byte, error) {
	rows, total, err := sheetRows(s)
	if err != nil {
		return nil, err
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 12, 15)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(fmt.Sprintf("Arbeitszeitnachweis %s %s %d", s.Name, monthNames[s.Month-1], s.Year), true)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("") // cp1252 deckt Umlaute, ß, € und Gedankenstriche ab
	font := func(style string, size float64) { pdf.SetFont("Helvetica", style, size) }
	text := func(w, h float64, s, border, align string, fill bool) {
		pdf.CellFormat(w, h, tr(s), border, 0, align, fill, 0, "")
	}
	const left, width = 15.0, 180.0

	font("B", 15)
	pdf.SetXY(left, 12)
	text(width, 8, "Arbeitszeitnachweis", "", "L", false)

	field := func(y float64, label string, x, w float64, value string) {
		font("B", 10)
		pdf.SetXY(x, y)
		text(28, 7, label, "", "L", false)
		font("", 10)
		text(w, 7, value, "1", "C", false)
	}
	field(24, "Firma:", left, 110, s.Company)
	field(33, "Name:", left, 110, s.Name)
	field(42, "Pers.-Nr.:", left, 40, s.PersNr)
	field(42, "Monat/Jahr:", left+75, 52, fmt.Sprintf("%s %d", monthNames[s.Month-1], s.Year))

	cols := []struct {
		head string
		w    float64
	}{{"Tag", 22}, {"Beginn", 20}, {"Pause", 18}, {"Ende", 20}, {"Dauer", 20}, {"*", 12}, {"Bemerkungen", 68}}
	y := 54.0
	pdf.SetFillColor(217, 217, 217)
	font("B", 9)
	pdf.SetXY(left, y)
	for _, c := range cols {
		text(c.w, 7, c.head, "1", "C", true)
	}
	y += 7
	const rowH = 5.9
	font("", 9)
	for _, r := range rows {
		pdf.SetXY(left, y)
		fill := r.Weekend
		pdf.SetFillColor(242, 242, 242)
		values := []string{r.Label, r.Start, r.Break, r.End, r.Duration, r.Code, r.Note}
		for i, c := range cols {
			align := "C"
			if i == 0 || i == len(cols)-1 {
				align = "L"
			}
			if i == 4 {
				font("B", 9)
			}
			v := values[i]
			if align == "L" && v != "" {
				v = " " + v
			}
			text(c.w, rowH, v, "1", align, fill)
			font("", 9)
		}
		y += rowH
	}

	y += 2
	font("B", 10)
	pdf.SetXY(left+60, y)
	text(20, 7, "Summe:", "", "R", false)
	font("B", 11)
	text(20, 7, clock(total), "B", "C", false)

	y += 10
	font("", 8)
	pdf.SetXY(left, y)
	text(width, 4, noteLine, "", "L", false)

	y += 18
	pdf.SetLineWidth(0.3)
	sign := func(x, w float64, label string) {
		pdf.Line(x, y, x+w, y)
		pdf.SetXY(x, y+1)
		text(w, 4, label, "", "C", false)
	}
	sign(left, 22, "Datum")
	sign(left+25, 60, "Unterschrift Arbeitnehmer/in")
	sign(left+95, 22, "Datum")
	sign(left+120, 60, "Unterschrift Arbeitgeber/in")

	pdf.SetXY(left, y+9)
	text(width, 4, "* Kürzel: K Krank · U Urlaub · UU unbezahlter Urlaub · F Feiertag · SA stundenweise abwesend · SU stundenweise Urlaub", "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
