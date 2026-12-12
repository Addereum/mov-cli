package cmd

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Addereum/mov-cli/internal/config"
	"github.com/spf13/cobra"
)

var pluginHTTPClient = &http.Client{Timeout: 15 * time.Second}

func sanitizePluginFilename(name string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(name))
	if clean == "" || clean == "." || clean == ".." || strings.ContainsAny(clean, `/\`) {
		return "", fmt.Errorf("invalid plugin name: %q", name)
	}
	if !strings.HasSuffix(clean, ".js") {
		clean += ".js"
	}
	return clean, nil
}

var pluginCmd = &cobra.Command{
	Use:   "plugin",
	Short: "Manage mov-cli JavaScript plugins",
}

var addCmd = &cobra.Command{
	Use:   "add [url]",
	Short: "Install a plugin from a URL",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		rawURL := args[0]

		// Auto-convert standard GitHub blob URLs to raw URLs
		downloadURL := rawURL
		if strings.Contains(rawURL, "github.com") && strings.Contains(rawURL, "/blob/") {
			downloadURL = strings.Replace(rawURL, "github.com", "raw.githubusercontent.com", 1)
			downloadURL = strings.Replace(downloadURL, "/blob/", "/", 1)
		}

		fmt.Printf("📥 Downloading plugin from %s...\n", downloadURL)
		resp, err := pluginHTTPClient.Get(downloadURL)
		if err != nil {
			fmt.Printf("❌ Failed to download: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			fmt.Printf("❌ Failed to download: HTTP %d\n", resp.StatusCode)
			os.Exit(1)
		}

		// Extract clean filename from URL (stripping query parameters)
		parsedURL, err := url.Parse(downloadURL)
		var rawName string
		if err == nil {
			rawName = filepath.Base(parsedURL.Path)
		} else {
			parts := strings.Split(downloadURL, "/")
			rawName = parts[len(parts)-1]
		}

		filename, err := sanitizePluginFilename(rawName)
		if err != nil {
			filename = "plugin.js"
		}

		destPath := filepath.Join(config.GetPluginsDir(), filename)
		out, err := os.Create(destPath)
		if err != nil {
			fmt.Printf("❌ Failed to create file: %v\n", err)
			os.Exit(1)
		}
		defer out.Close()

		if _, err := io.Copy(out, io.LimitReader(resp.Body, 5*1024*1024)); err != nil {
			fmt.Printf("❌ Failed to save file: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("✅ Plugin '%s' installed successfully to %s!\n", filename, destPath)
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all installed plugins",
	Run: func(cmd *cobra.Command, args []string) {
		plugins := config.ListInstalledPlugins()
		if len(plugins) == 0 {
			fmt.Println("No plugins installed.")
			fmt.Println("Install one using: mov-cli plugin add <url>")
			return
		}

		fmt.Println("🔌 Installed plugins:")
		for _, p := range plugins {
			fmt.Printf("  • %s (%s)\n", p.Name, p.Path)
		}
	},
}

var removeCmd = &cobra.Command{
	Use:     "remove [name]",
	Aliases: []string{"rm", "delete"},
	Short:   "Remove an installed plugin",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		// Prevent path traversal like "../../something"
		if strings.Contains(args[0], "..") || strings.ContainsAny(args[0], `/\`) {
			fmt.Printf("❌ Invalid plugin name: '%s'\n", args[0])
			os.Exit(1)
		}

		name, err := sanitizePluginFilename(args[0])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}

		userPluginPath := filepath.Join(config.GetPluginsDir(), name)
		if _, err := os.Stat(userPluginPath); os.IsNotExist(err) {
			fmt.Printf("❌ Plugin '%s' not found in user directory (%s)\n", name, config.GetPluginsDir())
			os.Exit(1)
		}

		if err := os.Remove(userPluginPath); err != nil {
			fmt.Printf("❌ Failed to remove plugin: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("✅ Plugin '%s' removed successfully.\n", name)
	},
}

func init() {
	pluginCmd.AddCommand(addCmd)
	pluginCmd.AddCommand(listCmd)
	pluginCmd.AddCommand(removeCmd)
	rootCmd.AddCommand(pluginCmd)
}
