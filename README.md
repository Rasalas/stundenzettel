# Stundenzettel

Ein kleines Windows-Programm für Betriebe mit wenigen Minijobberinnen und Minijobbern, etwa in Hotel, Pension oder Gastronomie: Dienstplan aus Monatsstunden planen, Abweichungen und Abwesenheiten eintragen, Stundenzettel als PDF zum Unterschreiben speichern.

Die Daten bleiben auf dem Rechner. Es gibt kein Konto und keinen Server.

## Was es kann

- **Dienstplan aus Monatsstunden**: Arbeitstage, übliche Startzeit je Wochentag und Stunden pro Monat eintragen. Das Programm verteilt die Stunden gleichmäßig und ohne Zufall auf die Arbeitstage, gerundet auf Viertel-, halbe oder volle Stunden. Alternativ feste Zeiten je Tag.
- **Änderungen ab einem Monat**: Neue Stunden oder Zeiten gelten ab einem gewählten Monat, frühere Monate bleiben unverändert.
- **Abweichungen eintragen**: Beginn, Ende und Bemerkung pro Tag korrigieren, zusätzliche Tage hinzufügen.
- **Krank, Urlaub, Feiertag**: per Ziehen über mehrere Tage, mit Shift-/Strg-Klick oder im Tagesdialog. Diese Tage werden mit der geplanten Zeit als bezahlt gerechnet, aber nicht als gearbeitet.
- **Übersichten**: gearbeitete und bezahlte Stunden pro Monat und Jahr, mit Stundenlohn auch Lohn und Minijob-Grenze.
- **Stundenzettel als PDF** mit Unterschriftsfeldern, Heftrand für die Lochung und auf Wunsch dem eigenen Logo (Einstellungen → Firma). Optional zusätzlich als Excel-Datei aus einer eigenen Vorlage.

## Ablauf, der rechtlich trägt

Für Minijobs und bestimmte Branchen (§ 2a SchwarzArbG, z. B. Gastronomie und Beherbergung) müssen Beginn, Ende und Dauer der **tatsächlichen** Arbeitszeit aufgezeichnet werden, spätestens nach sieben Tagen (§ 17 MiLoG). Der Dienstplan allein ist keine Aufzeichnung. Deshalb:

1. Vor Monatsbeginn den Dienstplan ausdrucken und austeilen.
2. Abweichungen spätestens nach sieben Tagen eintragen, im Programm oder auf dem Zettel.
3. Am Monatsende den Zettel neu speichern, von beiden unterschreiben lassen und nach der bezahlten Summe abrechnen (gearbeitete Stunden plus Krank, Urlaub und Feiertag).
4. Zettel mindestens zwei Jahre aufbewahren.

Das Programm ist ein Hilfsmittel, keine Rechtsberatung.

## Installation

`Stundenzettel.exe` aus dem [neuesten Release](../../releases/latest) herunterladen und starten. Eine Installation ist nicht nötig, WebView2 ist auf Windows 10 und 11 vorhanden.

Die Datei ist nicht mit einem kostenpflichtigen Zertifikat signiert. Beim ersten Start zeigt Windows deshalb „Der Computer wurde durch Windows geschützt“: über „Weitere Informationen“ → „Trotzdem ausführen“ starten.

## Daten

Alles liegt in `Dokumente\Stundenzettel`:

- `stundenzettel.db`: SQLite-Datenbank mit Personen, Arbeitszeiten, Einträgen und Einstellungen
- `Zettel\<Jahr>\<Jahr>-<Monat> <Name>.pdf`: gespeicherte Zettel (Speicherort in den Einstellungen änderbar)

Jede Änderung an einem Tag wird mit Zeitpunkt und altem und neuem Wert protokolliert, auch nach dem Löschen einer Person. Im Tagesdialog steht, wann zuletzt geändert wurde. So lässt sich belegen, dass Abweichungen rechtzeitig eingetragen wurden.

Vorhandene Zettel werden nur nach Rückfrage überschrieben, weil sie schon unterschrieben sein können. Personen lassen sich als JSON exportieren und importieren, ein Beispiel liegt in [`beispiel/personen.json`](beispiel/personen.json). Wochentage dürfen dort als `"Mo"`, `"Di"` … stehen. Zur Sicherung reicht es, den Ordner zu kopieren, während das Programm geschlossen ist.

## Eigene Excel-Vorlage

Ist in den Einstellungen eine Excel-Vorlage gewählt, entsteht zu jedem PDF zusätzlich eine `.xlsx`. Beim Auswählen schlägt das Programm anhand der Beschriftungen in der Vorlage vor, welche Zellen befüllt werden („Name“, „Beginn“, „Ende“, „Dauer“, „Bemerkung“, „Summe“ …). Die Zuordnung lässt sich prüfen, ändern und mit einem Testzettel ausprobieren. Leere Felder bleiben unbefüllt.

| Feld | Angabe |
|---|---|
| Firma, Name, Personalnummer, Monat | je eine Zelle; der Monat erhält das Datum des Monatsersten |
| Tage | erste Zeile und je eine Spalte für Tag, Beginn, Ende, Dauer, Kürzel, Bemerkung; 31 Zeilen ab der ersten |
| Summe, Hinweis zur Unterschrift | je eine Zelle |

Die verbreitete DATEV-Vorlage „Dokumentation der täglichen Arbeitszeit“ (hier nicht mitgeliefert) wird vollständig erkannt; ihr Aufbau lässt sich im Dialog auch per Knopf einsetzen. Formeln in den befüllten Zellen werden durch feste Werte ersetzt, damit der Zettel auch in Vorschauen und beim Drucken stimmt.

## Updates

Das Programm fragt beim Start bei GitHub nach einer neueren Version (abschaltbar in den Einstellungen). Unter Windows lässt es sich mit einem Klick aktualisieren: Es lädt die neue Version, prüft ihre ed25519-Signatur gegen den eingebauten Schlüssel, ersetzt sich und startet neu. Ohne gültige Signatur wird nichts installiert.

## Entwickeln

Voraussetzungen: Go, Node und die Wails-CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`).

```sh
go test ./...                            # Speicher, PDF, Excel, Dateien, Updates
node --test frontend/core.test.cjs       # Dienstplan-Berechnung
wails dev                                # Programm mit Live-Reload
wails build -platform windows/amd64      # build/bin/Stundenzettel.exe, auch vom Mac oder Linux aus
```

Mit `STUNDENZETTEL_DIR=/pfad` nutzt das Programm einen anderen Datenordner.

| Datei | Inhalt |
|---|---|
| `main.go`, `app.go` | Fenster und Funktionen für die Oberfläche |
| `store.go` | SQLite-Speicher mit Änderungsprotokoll |
| `sheet.go`, `pdf.go` | Zettel-Inhalt und PDF |
| `fonts/` | Schrift der PDFs: IBM Plex Sans, [SIL Open Font License](fonts/OFL.txt) |
| `excel.go` | Füllen einer eigenen Excel-Vorlage |
| `update.go`, `update_key.go` | Update-Prüfung und signierte Selbstaktualisierung |
| `cmd/updatesign` | Schlüssel erzeugen und Releases signieren |
| `frontend/src/index.html` | Oberfläche (ohne Framework) |
| `frontend/src/core.js` | Dienstplan, Plan und Ist, bezahlte Stunden; Mindestlohn je Jahr |

Den Mindestlohn für neue Jahre in `frontend/src/core.js` nachtragen.

## Release

```sh
make hooks         # einmalig: Commit-Nachrichten als Conventional Commits prüfen
make release-dry   # zeigt die nächste Version und die Release-Notes
make release       # taggt, pusht, gibt das Deployment frei und wartet auf das Release
```

Die Version ergibt sich aus den Commits seit dem letzten Tag: `feat` erhöht die Minor-, `fix` und `perf` die Patch-Version, `feat!:` oder eine Fußzeile `BREAKING CHANGE:` die Major-Version. Andere Typen (`chore`, `docs`, `ci`, `refactor` …) lösen allein kein Release aus. Die Release-Notes stehen im Tag und werden ins GitHub-Release übernommen.

Der Workflow läuft in der Umgebung `release`, die eine Freigabe verlangt; `make release` erteilt sie für dich (`-no-approve` lässt das weg). Er baut `Stundenzettel.exe`, signiert sie mit dem Secret `UPDATE_SIGNING_KEY` und legt das Release mit `Stundenzettel.exe` und `Stundenzettel.exe.sig` an.

Der öffentliche Schlüssel steht in `update_key.go`. Ein neuer Schlüssel (`go run ./cmd/updatesign keygen -write update_key.go`) heißt: Bereits installierte Programme nehmen keine automatischen Updates mehr an und müssen einmal von Hand aktualisiert werden.

## Lizenz

[MIT](LICENSE), © 2026 Torben Buck
