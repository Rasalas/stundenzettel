package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Beim Release per -ldflags "-X main.version=v1.2.3" gesetzt.
var version = "dev"

var (
	updateRepo    = "Rasalas/stundenzettel"
	githubAPI     = "https://api.github.com"
	updateClient  = &http.Client{Timeout: 60 * time.Second}
	assetName     = "Stundenzettel.exe"
	maxUpdateSize = int64(200 << 20)
)

type UpdateInfo struct {
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Available  bool   `json:"available"`
	URL        string `json:"url"`        // Release-Seite
	CanInstall bool   `json:"canInstall"` // Selbstaktualisierung möglich (Windows, Schlüssel vorhanden)
}

type release struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (a *App) Version() string { return version }

// parseVersion liest "v1.2.3"; ok=false für Entwicklerversionen.
func parseVersion(v string) (out [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func newer(latest, current string) bool {
	l, ok1 := parseVersion(latest)
	c, ok2 := parseVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func latestRelease() (release, error) {
	var r release
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/repos/%s/releases/latest", githubAPI, updateRepo), nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Stundenzettel/"+version)
	resp, err := updateClient.Do(req)
	if err != nil {
		return r, fmt.Errorf("Update-Server nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return r, fmt.Errorf("Update-Server antwortet mit %s", resp.Status)
	}
	return r, json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r)
}

func (a *App) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{Current: version}
	if _, ok := parseVersion(version); !ok {
		return info, nil // Entwicklerversion
	}
	r, err := latestRelease()
	if err != nil {
		return info, err
	}
	info.Latest, info.URL = r.TagName, r.HTMLURL
	info.Available = newer(r.TagName, version)
	info.CanInstall = info.Available && runtime.GOOS == "windows" && updatePublicKey != ""
	return info, nil
}

func download(url string) ([]byte, error) {
	resp, err := updateClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Download: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateSize+1))
	if int64(len(data)) > maxUpdateSize {
		return nil, errors.New("Download zu groß")
	}
	return data, err
}

// verifyUpdate prüft die ed25519-Signatur (Base64 in der .sig-Datei).
func verifyUpdate(data, sigFile []byte, publicKey string) error {
	pub, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("Update-Schlüssel ungültig")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigFile)))
	if err != nil || !ed25519.Verify(pub, data, sig) {
		return errors.New("Signatur des Updates stimmt nicht, Update abgebrochen")
	}
	return nil
}

// InstallUpdate lädt die neue Version, prüft die Signatur, ersetzt die laufende .exe und startet neu.
func (a *App) InstallUpdate() error {
	if runtime.GOOS != "windows" || updatePublicKey == "" {
		return errors.New("Automatische Updates sind hier nicht verfügbar")
	}
	r, err := latestRelease()
	if err != nil {
		return err
	}
	var exeURL, sigURL string
	for _, as := range r.Assets {
		switch as.Name {
		case assetName:
			exeURL = as.URL
		case assetName + ".sig":
			sigURL = as.URL
		}
	}
	if exeURL == "" || sigURL == "" {
		return errors.New("Im Release fehlt die Programmdatei oder ihre Signatur")
	}
	data, err := download(exeURL)
	if err != nil {
		return err
	}
	sig, err := download(sigURL)
	if err != nil {
		return err
	}
	if err := verifyUpdate(data, sig, updatePublicKey); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	// Eine laufende .exe lässt sich unter Windows umbenennen, aber nicht überschreiben.
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("Programmdatei kann nicht ersetzt werden: %w", err)
	}
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		os.Rename(old, exe)
		return err
	}
	if err := exec.Command(exe).Start(); err != nil {
		return fmt.Errorf("Neue Version installiert, Neustart fehlgeschlagen: %w", err)
	}
	wruntime.Quit(a.ctx)
	return nil
}

// cleanupOldVersion entfernt die beim letzten Update zurückgelassene alte .exe.
func cleanupOldVersion() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".old")
	}
}
