package tui

import (
	"fmt"

	"github.com/Addereum/mov-cli/internal/engine"
	fuzzyfinder "github.com/ktr0731/go-fuzzyfinder"
)

func SelectResult(results []engine.SearchResult) (engine.SearchResult, error) {
	if len(results) == 0 {
		return engine.SearchResult{}, fmt.Errorf("no results found")
	}

	idx, err := fuzzyfinder.Find(
		results,
		func(i int) string {
			return results[i].Title
		},
		fuzzyfinder.WithPromptString("mov-cli > "),
		fuzzyfinder.WithPreviewWindow(func(i, w, h int) string {
			if i == -1 {
				return ""
			}
			return fmt.Sprintf("Title:\n  %s\n\nURL:\n  %s\n\n[Enter] Play  •  [Esc] Cancel", results[i].Title, results[i].URL)
		}),
	)
	if err != nil {
		return engine.SearchResult{}, err
	}

	return results[idx], nil
}
