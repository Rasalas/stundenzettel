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

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const settingsFile = "einstellungen.json"

// App sind die Funktionen, die die Oberfläche aufruft.
type App struct {
	ctx     context.Context
	dataDir string // Dokumente\Stundenzettel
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

// LoadSettings liefert die gespeicherten Einstellungen oder "" beim ersten Start.
func (a *App) LoadSettings() (string, error) {
	b, err := os.ReadFile(filepath.Join(a.dataDir, settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

func (a *App) SaveSettings(data string) error {
	if !json.Valid([]byte(data)) {
		return errors.New("Einstellungen sind kein gültiges JSON")
	}
	return writeFileAtomic(filepath.Join(a.dataDir, settingsFile), []byte(data))
}

type WriteResult struct {
	Folder   string   `json:"folder"`
	Written  []string `json:"written"`
	Existing []string `json:"existing"` // nicht überschrieben, weil overwrite=false
}

func (a *App) DefaultOutputDir() string { return filepath.Join(a.dataDir, "Zettel") }

// WriteSheets speichert die Zettel als PDF unter <outputDir>\<Jahr>\ ("" = Standardordner),
// mit eigener Excel-Vorlage zusätzlich als .xlsx. Vorhandene Dateien bleiben ohne overwrite unangetastet.
func (a *App) WriteSheets(sheets []SheetRequest, outputDir, templatePath string, overwrite bool) (WriteResult, error) {
	res := WriteResult{Written: []string{}, Existing: []string{}}
	if outputDir == "" {
		outputDir = a.DefaultOutputDir()
	}
	builders := map[string]func(SheetRequest) ([]byte, error){".pdf": BuildPDF}
	if templatePath != "" {
		tmpl, err := os.ReadFile(templatePath)
		if err != nil {
			return res, fmt.Errorf("Excel-Vorlage nicht lesbar: %w", err)
		}
		builders[".xlsx"] = func(s SheetRequest) ([]byte, error) { return BuildSheet(tmpl, s) }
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

// ChooseTemplate lässt eine eigene Excel-Vorlage wählen und prüft, ob sie sich füllen lässt.
func (a *App) ChooseTemplate() (string, error) {
	path, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Excel-Vorlage wählen", Filters: []wruntime.FileFilter{{DisplayName: "Excel-Vorlage (*.xlsx)", Pattern: "*.xlsx"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if _, err := BuildSheet(b, SheetRequest{Name: "Test", Year: 2000, Month: 1}); err != nil {
		return "", fmt.Errorf("Die Vorlage lässt sich nicht füllen: %w", err)
	}
	return path, nil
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
