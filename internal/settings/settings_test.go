package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDeviceLimit(t *testing.T) {
	c := Defaults()
	for i := range MaxServers + 1 {
		c.AddServer(fmt.Sprint(i))
	}
	if len(c.Servers) != MaxServers || c.Servers[0] != fmt.Sprint(MaxServers-1) {
		t.Fatal("unexpected eviction")
	}
	c.AddServer("0")
	if c.Servers[0] != "0" || len(c.Servers) != MaxServers {
		t.Fatal("most recent device duplicated")
	}
	c.Computers["0"] = Computer{Alias: "Office", Name: "Mac", SavedAccount: "demo"}
	if c.Computers["0"].DisplayName() != "Office" {
		t.Fatal("alias ignored")
	}
	c.RemoveServer("0")
	if _, ok := c.Computers["0"]; ok || len(c.Servers) != MaxServers-1 {
		t.Fatal("stale device")
	}
}

func TestSettingsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Tesser", "config.json")
	c, err := Load(path)
	if err != nil || !reflect.DeepEqual(c, Defaults()) {
		t.Fatal("unexpected defaults")
	}
	c.AddServer("desk.local")
	c.Computers["desk.local"] = Computer{SavedAccount: "test", Favorite: true, CoverJPEG: "abc"}
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	c.FullScreen = false
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	restored, err := Load(path)
	if err != nil || !reflect.DeepEqual(c, restored) {
		t.Fatal("snapshot lost data")
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("corrupt settings ignored")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{" {
		t.Fatal("damaged file overwritten")
	}
}

func TestClipboardDefaultsAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, tc := range []struct {
		json string
		want bool
	}{
		{`{}`, true},
		{`{"SendClipboard":true,"AcceptClipboard":true}`, true},
		{`{"SendClipboard":false,"AcceptClipboard":true}`, false},
		{`{"AcceptClipboard":false}`, false},
		{`{"AutoSyncClipboard":false}`, false},
		{`{"AutoSyncClipboard":true,"AcceptClipboard":false}`, true},
	} {
		if err := os.WriteFile(path, []byte(tc.json), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if err != nil || cfg.AutoSyncClipboard != tc.want {
			t.Fatalf("config %s: sync=%t, err=%v", tc.json, cfg.AutoSyncClipboard, err)
		}
	}
}
