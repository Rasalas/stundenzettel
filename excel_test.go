package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// testTemplate baut eine kleine Vorlage im DATEV-Zellaufbau, mit Formeln und Rechentabelle wie dort.
func testTemplate(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	f.SetCellFormula("Sheet1", "B11", "H7+0")
	f.SetCellFormula("Sheet1", "F43", "Rechentabelle!K38")
	f.NewSheet("Rechentabelle")
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildSheet(t *testing.T) {
	data, err := BuildSheet(testTemplate(t), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sheet := f.GetSheetName(0)
	want := map[string]string{
		"E3": "Beispiel GmbH", "E5": "Erika Muster", "E7": "7",
		"B11": "Mo, 01", "C11": "9:00", "E11": "11:00", "F11": "2:00",
		"C12": "6:30", "H12": "Flaschen", "G13": "K", "F13": "",
		"B41": "Mi, 31", "F43": "3:45", "B44": noteLine,
	}
	for cell, v := range want {
		if got, _ := f.GetCellValue(sheet, cell); got != v {
			t.Errorf("%s = %q, want %q", cell, got, v)
		}
		if formula, _ := f.GetCellFormula(sheet, cell); formula != "" {
			t.Errorf("%s still has formula %q", cell, formula)
		}
	}
	if got, _ := f.GetCellValue(sheet, "H7", excelize.Options{RawCellValue: true}); got != "46447" { // 01.03.2027
		t.Errorf("H7 = %q", got)
	}
	if idx, _ := f.GetSheetIndex("Rechentabelle"); idx >= 0 {
		t.Error("Rechentabelle should be removed")
	}
}

func TestWriteSheetsWithTemplate(t *testing.T) {
	app := &App{dataDir: t.TempDir()}
	tmpl := filepath.Join(t.TempDir(), "vorlage.xlsx")
	os.WriteFile(tmpl, testTemplate(t), 0o644)
	res, err := app.WriteSheets([]SheetRequest{testRequest()}, "", tmpl, false)
	if err != nil || len(res.Written) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := app.WriteSheets([]SheetRequest{testRequest()}, "", "/gibt/es/nicht.xlsx", true); err == nil {
		t.Fatal("expected error for missing template")
	}
}

// Mit echter DATEV-Vorlage prüfen (nicht im Repo): DATEV_TEMPLATE=/pfad/vorlage.xlsx go test -run DATEV
func TestBuildSheetDATEV(t *testing.T) {
	path := os.Getenv("DATEV_TEMPLATE")
	if path == "" {
		t.Skip("DATEV_TEMPLATE nicht gesetzt")
	}
	tmpl, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := BuildSheet(tmpl, testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("SHEET_OUT"); out != "" {
		os.WriteFile(out, data, 0o644)
	}
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	sheet := f.GetSheetName(0)
	for cell, v := range map[string]string{"E5": "Erika Muster", "B11": "Mo, 01", "F11": "2:00", "B42": "", "F43": "3:45"} {
		if got, _ := f.GetCellValue(sheet, cell); got != v {
			t.Errorf("%s = %q, want %q", cell, got, v)
		}
	}
}
