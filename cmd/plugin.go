package cmd

import (
	"encoding/json"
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

func pluginRegistryPath() string {
	return filepath.Join(config.GetConfigDir(), "plugins.json")
}

func loadPluginSources() map[string]string {
	raw, err := os.ReadFile(pluginRegistryPath())
	if err != nil {
		return make(map[string]string)
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return make(map[string]string)
	}
	return m
}

func savePluginSources(m map[string]string) {
	if data, err := json.MarshalIndent(m, "", "  "); err == nil {
		_ = os.WriteFile(pluginRegistryPath(), data, 0644)
	}
}

func normalizePluginURL(rawURL string) string {
	downloadURL := rawURL
	if strings.Contains(rawURL, "github.com") && strings.Contains(rawURL, "/blob/") {
		downloadURL = strings.Replace(rawURL, "github.com", "raw.githubusercontent.com", 1)
		downloadURL = strings.Replace(downloadURL, "/blob/", "/", 1)
	}
	return downloadURL
}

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

func downloadPluginTo(downloadURL, destPath string) error {
	resp, err := pluginHTTPClient.Get(downloadURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, io.LimitReader(resp.Body, 5*1024*1024))
	return err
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
		downloadURL := normalizePluginURL(args[0])
		fmt.Printf("📥 Downloading plugin from %s...\n", downloadURL)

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
		if err := downloadPluginTo(downloadURL, destPath); err != nil {
			fmt.Printf("❌ Failed to download: %v\n", err)
			os.Exit(1)
		}

		// Remember source URL so `mov-cli plugin update` can refresh it later
		sources := loadPluginSources()
		sources[filename] = downloadURL
		savePluginSources(sources)

		fmt.Printf("✅ Plugin '%s' installed successfully to %s!\n", filename, destPath)
	},
}

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update all plugins installed via URL",
	Run: func(cmd *cobra.Command, args []string) {
		sources := loadPluginSources()
		if len(sources) == 0 {
			fmt.Println("No tracked URL plugins to update (install via 'mov-cli plugin add <url>').")
			return
		}
		updated := 0
		for filename, srcURL := range sources {
			destPath := filepath.Join(config.GetPluginsDir(), filename)
			fmt.Printf("🔄 Updating %s...\n", filename)
			if err := downloadPluginTo(srcURL, destPath); err != nil {
				fmt.Printf("  ❌ Failed: %v\n", err)
				continue
			}
			fmt.Printf("  ✅ Updated %s\n", filename)
			updated++
		}
		fmt.Printf("Done (%d/%d updated).\n", updated, len(sources))
	},
}

var newCmd = &cobra.Command{
	Use:   "new [name]",
	Short: "Create a starter JavaScript plugin template",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if strings.Contains(args[0], "..") || strings.ContainsAny(args[0], `/\`) {
			fmt.Printf("❌ Invalid plugin name: '%s'\n", args[0])
			os.Exit(1)
		}
		filename, err := sanitizePluginFilename(args[0])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		destPath := filepath.Join(config.GetPluginsDir(), filename)
		if _, err := os.Stat(destPath); err == nil {
			fmt.Printf("❌ Plugin '%s' already exists at %s\n", filename, destPath)
			os.Exit(1)
		}

		template := fmt.Sprintf(`// mov-cli v5 plugin: %s
// Available helpers:
//   __core.fetch(url, { method, headers, body }) -> string
//   __core.parseHTML(html, cssSelector, attrOrText) -> string[]
//   __core.runCmd("yt-dlp", ...args) -> string

function search(query) {
    // Example: fetch a page or API and return JSON array of { title, url, headers? }
    var html = __core.fetch("https://example.com/search?q=" + encodeURIComponent(query));
    var titles = __core.parseHTML(html, "a.result", "text");
    var links = __core.parseHTML(html, "a.result", "href");

    var results = [];
    for (var i = 0; i < titles.length && i < links.length; i++) {
        results.push({
            title: titles[i],
            url: links[i]
        });
    }
    return JSON.stringify(results);
}

// Optional 2nd stage: resolve a detail page URL into a direct stream URL + headers
// function resolve(pageUrl) {
//     return JSON.stringify({
//         url: pageUrl,
//         headers: { "Referer": "https://example.com/" }
//     });
// }
`, filename)

		if err := os.WriteFile(destPath, []byte(template), 0644); err != nil {
			fmt.Printf("❌ Failed to create plugin: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Created starter plugin at %s\n", destPath)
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

		sources := loadPluginSources()
		if _, ok := sources[name]; ok {
			delete(sources, name)
			savePluginSources(sources)
		}

		fmt.Printf("✅ Plugin '%s' removed successfully.\n", name)
	},
}

func init() {
	pluginCmd.AddCommand(addCmd)
	pluginCmd.AddCommand(updateCmd)
	pluginCmd.AddCommand(newCmd)
	pluginCmd.AddCommand(listCmd)
	pluginCmd.AddCommand(removeCmd)
	rootCmd.AddCommand(pluginCmd)
}
