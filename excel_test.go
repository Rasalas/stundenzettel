package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// datevLikeTemplate hat den DATEV-Zellaufbau samt Formeln und Rechentabelle.
func datevLikeTemplate(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	f.SetCellFormula("Sheet1", "B11", "H7+0")
	f.SetCellFormula("Sheet1", "B42", "H7+31")
	f.SetCellFormula("Sheet1", "F43", "Rechentabelle!K38")
	f.NewSheet("Rechentabelle")
	return save(t, f)
}

// customTemplate hat einen eigenen Aufbau mit Beschriftungen, Rahmen und verbundenen Zellen.
func customTemplate(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	const sh = "Sheet1"
	box, _ := f.NewStyle(&excelize.Style{Border: []excelize.Border{{Type: "left", Style: 1}, {Type: "right", Style: 1}, {Type: "top", Style: 1}, {Type: "bottom", Style: 1}}})
	f.SetCellValue(sh, "A1", "Betrieb:")
	f.MergeCell(sh, "C1", "E1")
	f.SetCellValue(sh, "C1", "Vorausgefüllt GmbH")
	f.SetCellValue(sh, "A2", "Name:")
	f.SetCellStyle(sh, "C2", "C2", box)
	f.SetCellValue(sh, "E2", "Monat:")
	f.SetCellStyle(sh, "F2", "F2", box)
	for col, label := range map[string]string{"A": "Datum", "B": "Beginn", "C": "Ende", "D": "Dauer", "E": "Bemerkung"} {
		f.SetCellValue(sh, col+"4", label)
	}
	f.SetCellValue(sh, "B5", "(Uhrzeit)")
	f.SetCellValue(sh, "C37", "Summe:")
	f.SetCellValue(sh, "Z99", "bleibt")
	return save(t, f)
}

func save(t *testing.T, f *excelize.File) []byte {
	t.Helper()
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func cells(t *testing.T, data []byte) (*excelize.File, func(string) string) {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sheet := f.GetSheetName(0)
	return f, func(c string) string { v, _ := f.GetCellValue(sheet, c); return v }
}

func TestBuildSheetDATEVMap(t *testing.T) {
	data, err := BuildSheet(datevLikeTemplate(t), DATEVTemplateMap(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	f, get := cells(t, data)
	want := map[string]string{
		"E3": "Beispiel GmbH", "E5": "Erika Muster", "E7": "7",
		"B11": "Mo, 01", "C11": "9:00", "E11": "11:00", "F11": "2:00",
		"C12": "6:30", "H12": "Flaschen", "G13": "K", "F13": "",
		"B41": "Mi, 31", "B42": "", "F43": "3:45", "B44": noteLine,
	}
	for c, v := range want {
		if got := get(c); got != v {
			t.Errorf("%s = %q, want %q", c, got, v)
		}
		if formula, _ := f.GetCellFormula(f.GetSheetName(0), c); formula != "" {
			t.Errorf("%s still has formula %q", c, formula)
		}
	}
	if raw, _ := f.GetCellValue(f.GetSheetName(0), "H7", excelize.Options{RawCellValue: true}); raw != "46447" { // 01.03.2027
		t.Errorf("H7 = %q", raw)
	}
	if idx, _ := f.GetSheetIndex("Rechentabelle"); idx >= 0 {
		t.Error("Rechentabelle should be removed")
	}
}

func TestDetectAndBuildCustomTemplate(t *testing.T) {
	tmpl := customTemplate(t)
	m, err := DetectTemplateMap(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	want := TemplateMap{Company: "C1", Name: "C2", Month: "F2", FirstRow: 6, Day: "A", Start: "B", End: "C", Duration: "D", Remark: "E", Sum: "D37", Note: "A38"}
	if m != want {
		t.Fatalf("detected %+v\nwant     %+v", m, want)
	}
	data, err := BuildSheet(tmpl, m, testRequest())
	if err != nil {
		t.Fatal(err)
	}
	_, get := cells(t, data)
	for c, v := range map[string]string{"C1": "Beispiel GmbH", "C2": "Erika Muster", "A6": "Mo, 01", "B6": "9:00", "D6": "2:00", "E7": "Flaschen", "A36": "Mi, 31", "D37": "3:45", "Z99": "bleibt", "B5": "(Uhrzeit)"} {
		if got := get(c); got != v {
			t.Errorf("%s = %q, want %q", c, got, v)
		}
	}
}

func TestTemplateMapValidate(t *testing.T) {
	if err := DATEVTemplateMap().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (TemplateMap{}).Validate(); err != nil {
		t.Fatal("empty map means: fill nothing")
	}
	for _, m := range []TemplateMap{{Name: "5E"}, {Start: "C1"}, {Start: "C"}} {
		if err := m.Validate(); err == nil {
			t.Errorf("%+v: expected error", m)
		}
	}
}

func TestWriteSheetsWithTemplate(t *testing.T) {
	app := &App{dataDir: t.TempDir()}
	tmpl := filepath.Join(t.TempDir(), "vorlage.xlsx")
	os.WriteFile(tmpl, datevLikeTemplate(t), 0o644)
	res, err := app.WriteSheets([]SheetRequest{testRequest()}, WriteOptions{TemplatePath: tmpl}, false)
	if err != nil || len(res.Written) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	bad := TemplateMap{Name: "nix"}
	if _, err := app.WriteSheets([]SheetRequest{testRequest()}, WriteOptions{TemplatePath: tmpl, TemplateMap: &bad}, true); err == nil {
		t.Fatal("expected error for invalid map")
	}
	if _, err := app.WriteSheets([]SheetRequest{testRequest()}, WriteOptions{TemplatePath: "/gibt/es/nicht.xlsx"}, true); err == nil {
		t.Fatal("expected error for missing template")
	}
}

// Mit echter DATEV-Vorlage prüfen (nicht im Repo): DATEV_TEMPLATE=/pfad/vorlage.xlsx go test -run DATEV
func TestDATEVTemplateFile(t *testing.T) {
	path := os.Getenv("DATEV_TEMPLATE")
	if path == "" {
		t.Skip("DATEV_TEMPLATE nicht gesetzt")
	}
	tmpl, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := DetectTemplateMap(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	if m != DATEVTemplateMap() {
		t.Errorf("detected %+v\nwant     %+v", m, DATEVTemplateMap())
	}
	data, err := BuildSheet(tmpl, m, testRequest())
	if err != nil {
		t.Fatal(err)
	}
	_, get := cells(t, data)
	for c, v := range map[string]string{"E5": "Erika Muster", "B11": "Mo, 01", "F11": "2:00", "B42": "", "F43": "3:45"} {
		if got := get(c); got != v {
			t.Errorf("%s = %q, want %q", c, got, v)
		}
	}
}

func TestBuildSheetBreakAndDuration(t *testing.T) {
	req := SheetRequest{Year: 2027, Month: 1, Days: []SheetDay{{Day: 8, Start: ptr(480), End: ptr(960), BreakMinutes: 30, Note: "Test"}}}
	data, err := BuildSheet(datevLikeTemplate(t), DATEVTemplateMap(), req)
	if err != nil {
		t.Fatal(err)
	}
	f, get := cells(t, data)
	defer f.Close()
	for c, v := range map[string]string{"C18": "8:00", "E18": "16:00", "F18": "7:30", "H18": "Pause 30 Min. · Test", "F43": "7:30"} {
		if got := get(c); got != v {
			t.Errorf("%s = %q, want %q", c, got, v)
		}
	}
}
