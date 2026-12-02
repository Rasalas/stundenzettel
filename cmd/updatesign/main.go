// updatesign erzeugt den Update-Schlüssel und signiert Release-Dateien.
//
//	go run ./cmd/updatesign keygen                       # einmalig, zeigt beide Schlüssel
//	go run ./cmd/updatesign keygen -write update_key.go  # öffentlichen eintragen, nur den geheimen ausgeben (für eine Pipe)
//	go run ./cmd/updatesign sign <datei>                 # schreibt <datei>.sig, Schlüssel aus UPDATE_SIGNING_KEY
//	go run ./cmd/updatesign verify <datei> <öffentlich>  # prüft <datei>.sig
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fail("Aufruf: updatesign keygen | sign <datei>")
	}
	switch os.Args[1] {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fail(err.Error())
		}
		if len(os.Args) == 4 && os.Args[2] == "-write" {
			src := fmt.Sprintf(keyFile, base64.StdEncoding.EncodeToString(pub))
			if err := os.WriteFile(os.Args[3], []byte(src), 0o644); err != nil {
				fail(err.Error())
			}
			fmt.Println(base64.StdEncoding.EncodeToString(priv))
			return
		}
		fmt.Println("Öffentlicher Schlüssel (in update_key.go eintragen):")
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		fmt.Println()
		fmt.Println("Geheimer Schlüssel (als GitHub-Secret UPDATE_SIGNING_KEY anlegen, nirgends speichern):")
		fmt.Println(base64.StdEncoding.EncodeToString(priv))
	case "sign":
		if len(os.Args) != 3 {
			fail("Aufruf: updatesign sign <datei>")
		}
		key, err := base64.StdEncoding.DecodeString(os.Getenv("UPDATE_SIGNING_KEY"))
		if err != nil || len(key) != ed25519.PrivateKeySize {
			fail("UPDATE_SIGNING_KEY fehlt oder ist ungültig")
		}
		data, err := os.ReadFile(os.Args[2])
		if err != nil {
			fail(err.Error())
		}
		sig := ed25519.Sign(ed25519.PrivateKey(key), data)
		if err := os.WriteFile(os.Args[2]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644); err != nil {
			fail(err.Error())
		}
		fmt.Println("signiert:", os.Args[2]+".sig")
	case "verify":
		if len(os.Args) != 4 {
			fail("Aufruf: updatesign verify <datei> <öffentlicher Schlüssel>")
		}
		pub, err := base64.StdEncoding.DecodeString(os.Args[3])
		data, err1 := os.ReadFile(os.Args[2])
		sigB64, err2 := os.ReadFile(os.Args[2] + ".sig")
		if err != nil || err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize {
			fail("Datei, Signatur oder Schlüssel nicht lesbar")
		}
		sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
		if err != nil || !ed25519.Verify(ed25519.PublicKey(pub), data, sig) {
			fail("Signatur ungültig")
		}
		fmt.Println("Signatur gültig")
	default:
		fail("unbekannter Befehl " + os.Args[1])
	}
}

const keyFile = `package main

// Öffentlicher Schlüssel für signierte Updates (ed25519, Base64), erzeugt mit
// ` + "`go run ./cmd/updatesign keygen`" + `. Leer = Programm aktualisiert sich nicht selbst.
const updatePublicKey = "%s"
`

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
