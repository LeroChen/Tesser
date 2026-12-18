// Package settings owns the Tesser device library and user preferences.
// Credentials are held separately by the Windows credential manager.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const MaxServers = 50

type Computer struct {
	Name, Alias, Username string
	SavedAccount          string
	Last                  time.Time
	Favorite              bool
	Cover                 int
	CoverJPEG             string
}

func (c Computer) DisplayName() string {
	if alias := strings.TrimSpace(c.Alias); alias != "" {
		return alias
	}
	return strings.TrimSpace(c.Name)
}

type Config struct {
	Servers                        []string
	Computers                      map[string]Computer
	ListView, SortByName           bool
	FullScreen, Stats              bool
	AutoUpdate                     bool
	DisplayMode                    string
	ScrollSpeed                    int
	AcceptClipboard, SendClipboard bool
}

func Defaults() Config {
	return Config{FullScreen: true, AutoUpdate: true, DisplayMode: "original", AcceptClipboard: true, SendClipboard: true, Computers: make(map[string]Computer)}
}

func (c *Config) AddServer(host string) {
	if i := slices.Index(c.Servers, host); i >= 0 {
		copy(c.Servers[1:i+1], c.Servers[:i])
		c.Servers[0] = host
		return
	}
	if len(c.Servers) < MaxServers {
		c.Servers = slices.Insert(c.Servers, 0, host)
	}
}

func (c *Config) RemoveServer(host string) {
	if i := slices.Index(c.Servers, host); i >= 0 {
		c.Servers = slices.Delete(c.Servers, i, i+1)
	}
	delete(c.Computers, host)
}

func Load(path string) (Config, error) {
	c := Defaults()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		return Defaults(), err
	}
	return c, nil
}

// Publish a complete file only after the new data is on disk.
func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
