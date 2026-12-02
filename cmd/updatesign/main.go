// updatesign erzeugt den Update-Schlüssel und signiert Release-Dateien.
//
//	go run ./cmd/updatesign keygen          # einmalig
//	go run ./cmd/updatesign sign <datei>    # schreibt <datei>.sig, Schlüssel aus UPDATE_SIGNING_KEY
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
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
	default:
		fail("unbekannter Befehl " + os.Args[1])
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
