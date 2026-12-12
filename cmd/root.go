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
	"github.com/Addereum/mov-cli/internal/player"
	"github.com/Addereum/mov-cli/internal/tui"
)

var (
	scraperFlag string
	qualityFlag string
)

var rootCmd = &cobra.Command{
	Use:   "mov-cli [query]",
	Short: "Watch everything from your terminal",
	Args:  cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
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

		fmt.Printf("[mov-cli] 🎬 Playing '%s' via MPV...\n", selected.Title)

		if err := player.PlayVideo(stream.URL, stream.Headers, qualityFlag); err != nil {
			fmt.Printf("[mov-cli] ❌ Playback Error: %v\n", err)
			os.Exit(1)
		}
	},
}

func init() {
	rootCmd.Flags().StringVarP(&scraperFlag, "scraper", "s", "youtube", "Scraper / plugin to use (default: youtube)")
	rootCmd.Flags().StringVarP(&qualityFlag, "quality", "q", "best", "Max video quality (e.g. 1080, 720, 480, best)")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
