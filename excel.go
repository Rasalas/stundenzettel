package main

import (
	"bytes"
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"
)

// Zellaufbau einer eigenen Excel-Vorlage. Er entspricht der verbreiteten DATEV-Vorlage
// „Dokumentation der täglichen Arbeitszeit“, die sich so direkt verwenden lässt.
const (
	companyCell = "E3"
	nameCell    = "E5"
	persNrCell  = "E7"
	dateCell    = "H7"
	firstDayRow = 11 // Zeile des 1. Kalendertags, bis Zeile 41
	sumCell     = "F43"
	noteCell    = "B44"
)

// BuildSheet füllt eine eigene Vorlage mit festen Werten statt Formeln,
// damit der Zettel auch in Vorschauen (Quick Look, Explorer) und beim Drucken stimmt.
func BuildSheet(template []byte, s SheetRequest) ([]byte, error) {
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

	// set ersetzt auch Formeln der Vorlage; der erste Fehler bleibt in err stehen.
	set := func(cell string, v any) {
		if err != nil {
			return
		}
		if err = f.SetCellFormula(sheet, cell, ""); err == nil {
			err = f.SetCellValue(sheet, cell, v)
		}
	}
	timeStyle, _ := f.GetCellStyle(sheet, "C11")

	if s.Company != "" {
		set(companyCell, s.Company)
	}
	set(nameCell, s.Name)
	set(persNrCell, s.PersNr)
	set(dateCell, time.Date(s.Year, time.Month(s.Month), 1, 0, 0, 0, 0, time.UTC))
	for i, r := range rows {
		row := firstDayRow + i
		cell := func(col string) string { return fmt.Sprintf("%s%d", col, row) }
		for _, col := range []string{"C", "E", "F"} {
			// In der DATEV-Vorlage fehlt einzelnen Zellen das Zeitformat (z. B. E22).
			if st, _ := f.GetCellStyle(sheet, cell(col)); st == 0 && err == nil {
				err = f.SetCellStyle(sheet, cell(col), cell(col), timeStyle)
			}
		}
		set(cell("B"), r.Label)
		set(cell("C"), r.Start)
		set(cell("E"), r.End)
		set(cell("F"), r.Duration)
		set(cell("G"), r.Code)
		set(cell("H"), r.Note)
	}
	// Die DATEV-Vorlage hat eine 32. Zeile, deren Formel sonst „0“ zeigt.
	set("B42", "")
	set("F42", "")
	set(sumCell, clock(total))
	set(noteCell, noteLine)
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
