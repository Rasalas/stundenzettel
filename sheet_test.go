package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func ptr(v int) *int { return &v }

func testRequest() SheetRequest {
	return SheetRequest{Company: "Beispiel GmbH", Name: "Erika Muster", PersNr: "7", Year: 2027, Month: 3, Days: []SheetDay{
		{Day: 1, Start: ptr(9 * 60), End: ptr(11 * 60)},
		{Day: 2, Start: ptr(6*60 + 30), End: ptr(8*60 + 15), Note: "Flaschen"},
		{Day: 3, Code: "K"},
	}}
}

func TestSheetRows(t *testing.T) {
	rows, total, err := sheetRows(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if total != 120+105 {
		t.Errorf("total = %d", total)
	}
	want := []sheetRow{
		{Label: "Mo, 01", Start: "9:00", End: "11:00", Duration: "2:00"},
		{Label: "Di, 02", Start: "6:30", End: "8:15", Duration: "1:45", Note: "Flaschen"},
		{Label: "Mi, 03", Code: "K"},
	}
	for i, w := range want {
		if rows[i] != w {
			t.Errorf("row %d = %+v, want %+v", i+1, rows[i], w)
		}
	}
	if rows[5].Label != "Sa, 06" || !rows[5].Weekend || rows[30].Label != "Mi, 31" {
		t.Errorf("labels: %+v %+v", rows[5], rows[30])
	}
	feb, _, _ := sheetRows(SheetRequest{Year: 2027, Month: 2})
	if feb[27].Label != "So, 28" || feb[28].Label != "" {
		t.Errorf("February: %q %q", feb[27].Label, feb[28].Label)
	}
}

func TestSheetRowsRejectsBadDays(t *testing.T) {
	bad := []SheetDay{
		{Day: 29, Start: ptr(540), End: ptr(600)},
		{Day: 1, Start: ptr(600), End: ptr(540)},
		{Day: 1, Start: ptr(540)},
		{Day: 1, Code: "XY"},
	}
	for _, d := range bad {
		if _, err := BuildPDF(SheetRequest{Name: "X", Year: 2027, Month: 2, Days: []SheetDay{d}}); err == nil {
			t.Errorf("%+v: expected error", d)
		}
	}
}

func TestBuildPDF(t *testing.T) {
	data, err := BuildPDF(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("PDF_OUT"); out != "" { // zum Ansehen
		os.WriteFile(out, data, 0o644)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Count(data, []byte("/Type /Page\n")) != 1 {
		t.Fatalf("expected a one-page PDF, got %d bytes", len(data))
	}
}

func TestWriteSheetsKeepsExisting(t *testing.T) {
	app := &App{dataDir: t.TempDir()}
	req := []SheetRequest{testRequest()}
	res, err := app.WriteSheets(req, WriteOptions{}, false)
	if err != nil || len(res.Written) != 1 {
		t.Fatalf("first write: %+v %v", res, err)
	}
	path := filepath.Join(app.dataDir, "Zettel", "2027", "2027-03 Erika Muster.pdf")
	os.WriteFile(path, []byte("unterschrieben"), 0o644)

	res, err = app.WriteSheets(req, WriteOptions{}, false)
	if err != nil || len(res.Written) != 0 || len(res.Existing) != 1 {
		t.Fatalf("second write: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "unterschrieben" {
		t.Fatal("existing file was overwritten")
	}
	if res, _ = app.WriteSheets(req, WriteOptions{}, true); len(res.Written) != 1 {
		t.Fatalf("overwrite: %+v", res)
	}
}

func TestWriteSheetsCustomFolder(t *testing.T) {
	app := &App{dataDir: t.TempDir()}
	out := t.TempDir()
	res, err := app.WriteSheets([]SheetRequest{testRequest()}, WriteOptions{OutputDir: out}, false)
	if err != nil || res.Folder != filepath.Join(out, "2027") {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(out, "2027", "2027-03 Erika Muster.pdf")); err != nil {
		t.Fatal(err)
	}
}

func TestSheetFileName(t *testing.T) {
	if got := sheetFileName(SheetRequest{Name: `A/B: "C"`, Year: 2027, Month: 1}); got != "2027-01 AB C" {
		t.Fatalf("got %q", got)
	}
}

func TestSheetRowsDeductExplicitBreak(t *testing.T) {
	req := SheetRequest{Year: 2027, Month: 1, Days: []SheetDay{{Day: 8, Start: ptr(480), End: ptr(960), BreakMinutes: 30}}}
	rows, total, err := sheetRows(req)
	if err != nil || total != 450 || rows[7].Start != "8:00" || rows[7].End != "16:00" || rows[7].Duration != "7:30" || rows[7].Break != "30 Min." {
		t.Fatalf("rows[7]=%+v, total=%d, err=%v", rows[7], total, err)
	}
	for _, invalid := range []int{-1, 480, 481} {
		req.Days[0].BreakMinutes = invalid
		if _, _, err := sheetRows(req); err == nil {
			t.Fatalf("accepted pause of %d", invalid)
		}
	}
	req.Days[0] = SheetDay{Day: 8, BreakMinutes: 30}
	if _, _, err := sheetRows(req); err == nil {
		t.Fatal("accepted pause without times")
	}
}
