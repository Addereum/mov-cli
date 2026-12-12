package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Addereum/mov-cli/internal/config"
)

const maxHistoryEntries = 50

type Entry struct {
	Title    string            `json:"title"`
	URL      string            `json:"url"`
	Scraper  string            `json:"scraper"`
	Headers  map[string]string `json:"headers,omitempty"`
	PlayedAt string            `json:"played_at"`
}

func historyPath() string {
	return filepath.Join(config.GetConfigDir(), "history.json")
}

func Load() []Entry {
	raw, err := os.ReadFile(historyPath())
	if err != nil {
		return nil
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	return entries
}

func Add(title, url, scraper string, headers map[string]string) {
	entries := Load()

	// Deduplicate by URL so the latest play moves to the top
	filtered := make([]Entry, 0, len(entries)+1)
	filtered = append(filtered, Entry{
		Title:    title,
		URL:      url,
		Scraper:  scraper,
		Headers:  headers,
		PlayedAt: time.Now().Format("2006-01-02 15:04"),
	})
	for _, e := range entries {
		if e.URL == url {
			continue
		}
		filtered = append(filtered, e)
		if len(filtered) >= maxHistoryEntries {
			break
		}
	}

	if data, err := json.MarshalIndent(filtered, "", "  "); err == nil {
		_ = os.WriteFile(historyPath(), data, 0644)
	}
}
