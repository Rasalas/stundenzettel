package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v1.2.0", "v1.1.9", true}, {"v1.10.0", "v1.9.0", true}, {"v1.2.0", "v1.2.0", false},
		{"v1.1.0", "v1.2.0", false}, {"v2.0.0", "dev", false}, {"nightly", "v1.0.0", false},
	}
	for _, c := range cases {
		if got := newer(c.latest, c.current); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

func TestVerifyUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	data := []byte("neue exe")
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)) + "\n")
	if err := verifyUpdate(data, sig, pubB64); err != nil {
		t.Fatal(err)
	}
	if err := verifyUpdate([]byte("manipuliert"), sig, pubB64); err == nil {
		t.Fatal("tampered data accepted")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if err := verifyUpdate(data, sig, base64.StdEncoding.EncodeToString(other)); err == nil {
		t.Fatal("wrong key accepted")
	}
}

func TestCheckUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+updateRepo+"/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"tag_name":"v1.3.0","html_url":"https://example.org/r","assets":[]}`))
	}))
	defer srv.Close()
	oldAPI, oldVersion := githubAPI, version
	defer func() { githubAPI, version = oldAPI, oldVersion }()
	githubAPI = srv.URL

	version = "v1.2.0"
	info, err := (&App{}).CheckUpdate()
	if err != nil || !info.Available || info.Latest != "v1.3.0" || info.URL != "https://example.org/r" {
		t.Fatalf("%+v %v", info, err)
	}
	version = "dev"
	if info, _ := (&App{}).CheckUpdate(); info.Available {
		t.Fatal("dev build must not offer updates")
	}
}
