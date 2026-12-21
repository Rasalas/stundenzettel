package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	dbFile     = "stundenzettel.db"
	legacyFile = "einstellungen.json" // Speicherformat vor der Datenbank
)

// App sind die Funktionen, die die Oberfläche aufruft.
type App struct {
	ctx           context.Context
	dataDir       string // Dokumente\Stundenzettel
	store         *Store
	storeErr      error
	legacyPending bool // einstellungen.json geladen, wird nach dem ersten Speichern umbenannt
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	cleanupOldVersion()
	if dir := os.Getenv("STUNDENZETTEL_DIR"); dir != "" { // für Tests
		a.dataDir = dir
		return
	}
	docs, err := documentsDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		docs = home
	}
	a.dataDir = filepath.Join(docs, "Stundenzettel")
}

func (a *App) DataDir() string { return a.dataDir }

func (a *App) openStore() (*Store, error) {
	if a.store == nil && a.storeErr == nil {
		a.store, a.storeErr = OpenStore(filepath.Join(a.dataDir, dbFile))
	}
	return a.store, a.storeErr
}

func (a *App) shutdown(ctx context.Context) {
	if a.store != nil {
		a.store.Close()
	}
}

// LoadSettings liefert den gespeicherten Zustand als JSON.
// Ist die Datenbank leer, kommt einmalig die alte einstellungen.json; die Oberfläche
// bringt sie ins aktuelle Format und speichert sie dann in die Datenbank.
func (a *App) LoadSettings() (string, error) {
	st, err := a.openStore()
	if err != nil {
		return "", err
	}
	if empty, err := st.Empty(); err != nil {
		return "", err
	} else if empty {
		b, err := os.ReadFile(filepath.Join(a.dataDir, legacyFile))
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		a.legacyPending = true
		return string(b), nil
	}
	state, err := st.Load()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(state)
	return string(b), err
}

// NeedsMigration meldet, dass LoadSettings die alte einstellungen.json geliefert hat.
func (a *App) NeedsMigration() bool { return a.legacyPending }

// SaveSettings speichert den ganzen Zustand und liefert ihn mit Zeitstempeln zurück.
func (a *App) SaveSettings(data string) (string, error) {
	st, err := a.openStore()
	if err != nil {
		return "", err
	}
	var state State
	if err := json.Unmarshal([]byte(data), &state); err != nil {
		return "", fmt.Errorf("Daten ungültig: %w", err)
	}
	if err := st.Save(state); err != nil {
		return "", err
	}
	if a.legacyPending {
		a.legacyPending = false
		old := filepath.Join(a.dataDir, legacyFile)
		os.Rename(old, old+".übernommen")
	}
	return a.LoadSettings()
}

// History liefert die Änderungen an einem Tag.
func (a *App) History(personID, month string, day int) ([]LogEntry, error) {
	st, err := a.openStore()
	if err != nil {
		return nil, err
	}
	return st.History(personID, month, day)
}

type WriteResult struct {
	Folder   string   `json:"folder"`
	Written  []string `json:"written"`
	Existing []string `json:"existing"` // nicht überschrieben, weil overwrite=false
}

func (a *App) DefaultOutputDir() string { return filepath.Join(a.dataDir, "Zettel") }

// WriteOptions kommen aus den Einstellungen der Oberfläche.
type WriteOptions struct {
	OutputDir    string       `json:"outputDir"`    // "" = Standardordner
	Logo         string       `json:"logo"`         // PNG als data-URL, "" = keins
	TemplatePath string       `json:"templatePath"` // "" = nur PDF
	TemplateMap  *TemplateMap `json:"templateMap"`  // nil = DATEV-Aufbau
}

func (o WriteOptions) templateMap() TemplateMap {
	if o.TemplateMap != nil {
		return *o.TemplateMap
	}
	return DATEVTemplateMap()
}

// WriteSheets speichert die Zettel als PDF unter <OutputDir>\<Jahr>\,
// mit eigener Excel-Vorlage zusätzlich als .xlsx. Vorhandene Dateien bleiben ohne overwrite unangetastet.
func (a *App) WriteSheets(sheets []SheetRequest, opts WriteOptions, overwrite bool) (WriteResult, error) {
	res := WriteResult{Written: []string{}, Existing: []string{}}
	outputDir := opts.OutputDir
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}
	logo, err := decodeLogo(opts.Logo)
	if err != nil {
		return res, err
	}
	builders := map[string]func(SheetRequest) ([]byte, error){
		".pdf": func(s SheetRequest) ([]byte, error) { return BuildPDF(s, logo) },
	}
	if opts.TemplatePath != "" {
		tmpl, err := os.ReadFile(opts.TemplatePath)
		if err != nil {
			return res, fmt.Errorf("Excel-Vorlage nicht lesbar: %w", err)
		}
		m := opts.templateMap()
		if err := m.Validate(); err != nil {
			return res, fmt.Errorf("Zuordnung der Excel-Vorlage: %w", err)
		}
		builders[".xlsx"] = func(s SheetRequest) ([]byte, error) { return BuildSheet(tmpl, m, s) }
	}
	for _, s := range sheets {
		dir := filepath.Join(outputDir, fmt.Sprint(s.Year))
		res.Folder = dir
		for _, ext := range []string{".pdf", ".xlsx"} {
			build, ok := builders[ext]
			if !ok {
				continue
			}
			path := filepath.Join(dir, sheetFileName(s)+ext)
			if _, err := os.Stat(path); err == nil && !overwrite {
				res.Existing = append(res.Existing, filepath.Base(path))
				continue
			}
			data, err := build(s)
			if err != nil {
				return res, fmt.Errorf("%s: %w", s.Name, err)
			}
			if err := writeFileAtomic(path, data); err != nil {
				if strings.Contains(err.Error(), "used by another process") {
					return res, fmt.Errorf("%s ist noch geöffnet", filepath.Base(path))
				}
				return res, err
			}
			res.Written = append(res.Written, filepath.Base(path))
		}
	}
	return res, nil
}

type TemplateChoice struct {
	Path string      `json:"path"`
	Map  TemplateMap `json:"map"` // erkannter Vorschlag
}

// ChooseTemplate lässt eine Excel-Vorlage wählen und schlägt eine Zuordnung vor.
func (a *App) ChooseTemplate() (*TemplateChoice, error) {
	path, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Excel-Vorlage wählen", Filters: []wruntime.FileFilter{{DisplayName: "Excel-Vorlage (*.xlsx)", Pattern: "*.xlsx"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := DetectTemplateMap(b)
	if err != nil {
		return nil, fmt.Errorf("Die Datei lässt sich nicht als Excel-Vorlage öffnen: %w", err)
	}
	return &TemplateChoice{Path: path, Map: m}, nil
}

// TestTemplate füllt die Vorlage mit Beispielwerten und öffnet das Ergebnis.
func (a *App) TestTemplate(path string, m TemplateMap) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Excel-Vorlage nicht lesbar: %w", err)
	}
	data, err := BuildSheet(b, m, sampleRequest())
	if err != nil {
		return err
	}
	out := filepath.Join(os.TempDir(), "Stundenzettel-Testzettel.xlsx")
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	return openPath(out)
}

func sampleRequest() SheetRequest {
	now := time.Now()
	start, end := 9*60, 11*60+30
	return SheetRequest{
		Company: "Beispiel GmbH", Name: "Erika Muster", PersNr: "123", Year: now.Year(), Month: int(now.Month()),
		Days: []SheetDay{{Day: 1, Start: &start, End: &end, Note: "Beispiel-Bemerkung"}, {Day: 2, Code: "K"}},
	}
}

// ChooseFolder lässt einen Ordner wählen; "" bei Abbruch.
func (a *App) ChooseFolder(current string) (string, error) {
	return wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Speicherort für Zettel", DefaultDirectory: current, CanCreateDirectories: true,
	})
}

// OpenFolder öffnet einen Ordner im Explorer bzw. Finder ("" = Datenordner).
func (a *App) OpenFolder(path string) error {
	if path == "" {
		path = a.dataDir
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	return openPath(path)
}

// openPath öffnet Ordner oder Datei mit dem Standardprogramm des Systems.
func openPath(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

func sheetFileName(s SheetRequest) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return -1
		}
		return r
	}, s.Name)
	return fmt.Sprintf("%d-%02d %s", s.Year, s.Month, strings.TrimSpace(name))
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

var jsonFilter = []wruntime.FileFilter{{DisplayName: "Personen-Datei (*.json)", Pattern: "*.json"}}

// ImportFile lässt eine JSON-Datei wählen und liefert ihren Inhalt; "" bei Abbruch.
func (a *App) ImportFile() (string, error) {
	path, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{Title: "Personen importieren", Filters: jsonFilter})
	if err != nil || path == "" {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !json.Valid(b) {
		return "", errors.New("Die Datei ist kein gültiges JSON")
	}
	return string(b), nil
}

// ExportFile speichert data an einem gewählten Ort; liefert den Pfad, "" bei Abbruch.
func (a *App) ExportFile(data string) (string, error) {
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title: "Personen exportieren", DefaultFilename: "stundenzettel-personen.json", Filters: jsonFilter,
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, []byte(data), 0o644)
}
