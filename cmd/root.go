package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"

	"github.com/Addereum/mov-cli/internal/config"
	"github.com/Addereum/mov-cli/internal/engine"
	"github.com/Addereum/mov-cli/internal/history"
	"github.com/Addereum/mov-cli/internal/player"
	"github.com/Addereum/mov-cli/internal/tui"
)

var (
	scraperFlag  string
	qualityFlag  string
	audioFlag    bool
	downloadFlag bool
	recordFlag   bool
	outputFlag   string
	historyFlag  bool
)

var rootCmd = &cobra.Command{
	Use:   "mov-cli [query]",
	Short: "Watch everything from your terminal",
	Args:  cobra.ArbitraryArgs,
	Run: func(cmd *cobra.Command, args []string) {
		// Watch-History & Resume mode (-H / --history)
		if historyFlag {
			entries := history.Load()
			if len(entries) == 0 {
				fmt.Println("[mov-cli] No watch history yet.")
				return
			}
			var items []engine.SearchResult
			for _, e := range entries {
				items = append(items, engine.SearchResult{
					Title:   fmt.Sprintf("[%s] %s (%s)", e.Scraper, e.Title, e.PlayedAt),
					URL:     e.URL,
					Headers: e.Headers,
				})
			}
			selected, err := tui.SelectResult(items)
			if err != nil {
				fmt.Println("\n[mov-cli] ❌ Cancelled.")
				return
			}
			playOrDownload(selected.Title, selected.URL, "history", selected.Headers)
			return
		}

		if len(args) == 0 {
			_ = cmd.Help()
			os.Exit(1)
		}

		query := strings.Join(args, " ")

		pluginPath, err := config.FindPlugin(scraperFlag)
		if err != nil {
			fmt.Printf("[mov-cli] ❌ %v\n", err)
			fmt.Println("Tip: Check available plugins with 'mov-cli plugin list' or install one with 'mov-cli plugin add <url>'")
			os.Exit(1)
		}

		s := spinner.New(spinner.CharSets[14], 100*time.Millisecond)
		s.Suffix = fmt.Sprintf(" 🔍 Scraping [%s] for '%s'...", scraperFlag, query)
		s.Color("cyan", "bold")
		s.Start()

		results, err := engine.RunJSPlugin(pluginPath, query)
		s.Stop()

		if err != nil {
			fmt.Printf("\n[mov-cli] ❌ Plugin crashed gracefully!\nDetails: %v\n", err)
			os.Exit(1)
		}

		if len(results) == 0 {
			fmt.Println("[mov-cli] ❌ No results found.")
			os.Exit(1)
		}

		selected, err := tui.SelectResult(results)
		if err != nil {
			fmt.Println("\n[mov-cli] ❌ Cancelled.")
			os.Exit(0)
		}

		// Optional 2nd-stage stream resolution if plugin exports resolve(url)
		stream, err := engine.ResolveStream(pluginPath, selected)
		if err != nil {
			fmt.Printf("[mov-cli] ❌ Failed to resolve stream: %v\n", err)
			os.Exit(1)
		}

		playOrDownload(selected.Title, stream.URL, scraperFlag, stream.Headers)
	},
}

func playOrDownload(title, streamURL, scraper string, headers map[string]string) {
	if downloadFlag {
		if err := player.DownloadVideo(streamURL, headers, qualityFlag, audioFlag, outputFlag); err != nil {
			fmt.Printf("[mov-cli] ❌ Download Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[mov-cli] ✅ Download finished.")
		return
	}

	var recPath string
	if recordFlag {
		var err error
		recPath, err = player.ResolveRecordPath(outputFlag, title)
		if err != nil {
			fmt.Printf("[mov-cli] ❌ Invalid output path: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[mov-cli] 🔴 Recording live stream to %s\n", recPath)
	}

	if scraper != "history" {
		history.Add(title, streamURL, scraper, headers)
	}

	if audioFlag {
		fmt.Printf("[mov-cli] 🎧 Playing Audio '%s' via MPV...\n", title)
	} else {
		fmt.Printf("[mov-cli] 🎬 Playing '%s' via MPV...\n", title)
	}

	if err := player.PlayVideo(streamURL, headers, qualityFlag, audioFlag, recPath); err != nil {
		fmt.Printf("[mov-cli] ❌ Playback Error: %v\n", err)
		os.Exit(1)
	}

	if recPath != "" {
		fmt.Printf("[mov-cli] ✅ Recording saved to %s\n", recPath)
	}
}

func init() {
	rootCmd.Flags().StringVarP(&scraperFlag, "scraper", "s", "youtube", "Scraper / plugin to use (default: youtube)")
	rootCmd.Flags().StringVarP(&qualityFlag, "quality", "q", "best", "Max video quality (e.g. 1080, 720, 480, best)")
	rootCmd.Flags().BoolVarP(&audioFlag, "audio", "a", false, "Audio-only mode (mpv --no-video / mp3 download)")
	rootCmd.Flags().BoolVarP(&downloadFlag, "download", "d", false, "Download/record headless via yt-dlp (crash-safe MPEG-TS for livestreams)")
	rootCmd.Flags().BoolVarP(&recordFlag, "record", "r", false, "Watch live in MPV AND record simultaneously (--stream-record)")
	rootCmd.Flags().StringVarP(&outputFlag, "output", "o", "", "Output directory or file path for -r / -d (default: ~/Downloads)")
	rootCmd.Flags().BoolVarP(&historyFlag, "history", "H", false, "Browse watch history and resume playback")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
