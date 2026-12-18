// SPDX-License-Identifier: GPL-2.0-or-later
// Verify the identity-bound MyGo signature using only the public key.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func read(path string) []byte { b, err := os.ReadFile(path); check(err); return b }
func decode(s string) []byte  { b, err := base64.StdEncoding.DecodeString(s); check(err); return b }

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: verifyupdate manifest archive")
	}
	var app struct {
		Identifier, Version string
		Updates             struct{ Github, PublicKey string }
	}
	var m struct {
		Signature2, URL, Version string
		Size                     int
	}
	check(json.Unmarshal(read("mygo.json"), &app))
	check(json.Unmarshal(read(os.Args[1]), &m))
	name := "tesser-" + app.Version + "-windows-amd64.tar.gz"
	expected := "https://github.com/" + app.Updates.Github + "/releases/download/v" + app.Version + "/" + name
	data := read(os.Args[2])
	if filepath.Base(os.Args[2]) != name || m.URL != expected || m.Version != app.Version || len(data) != m.Size {
		log.Fatal("update metadata mismatch")
	}
	key := decode(app.Updates.PublicKey)
	statement := fmt.Appendf(nil, "mygo-update-file-2\napp %s\nkind archive\ntarget windows-amd64\nversion %s\nfrom \nsha256 %x\n", app.Identifier, m.Version, sha256.Sum256(data))
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, statement, decode(m.Signature2)) {
		log.Fatal("invalid update signature")
	}
	fmt.Println("Verified MyGo update signature for", app.Identifier, m.Version)
}
