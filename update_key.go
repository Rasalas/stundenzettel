package main

// Öffentlicher Schlüssel für signierte Updates (ed25519, Base64), erzeugt mit
// `go run ./cmd/updatesign keygen`. Leer = Programm aktualisiert sich nicht selbst.
const updatePublicKey = "z27QcYwL5qPh7NqK57uIAlCgJundxq9VcRea3eDmIrc="
