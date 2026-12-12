package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/dop251/goja"
)

const (
	defaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	httpTimeout      = 15 * time.Second
	cmdTimeout       = 20 * time.Second
)

var sharedHTTPClient = &http.Client{
	Timeout: httpTimeout,
	Transport: &http.Transport{
		MaxIdleConns:        20,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	},
}

// Allowed external binaries for __core.runCmd (prevents arbitrary RCE from third-party plugins).
// Set MOV_CLI_ALLOW_ALL_CMDS=1 to bypass if explicitly needed.
var allowedCmds = map[string]bool{
	"yt-dlp":  true,
	"curl":    true,
	"ffmpeg":  true,
	"ffprobe": true,
}

type SearchResult struct {
	Title   string            `json:"title"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

type ResolvedStream struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

type fetchOptions struct {
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

func newPluginVM(scriptPath string) (*goja.Runtime, error) {
	scriptBytes, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read plugin: %v", err)
	}

	vm := goja.New()
	coreObj := vm.NewObject()

	// Safe helper: Run allowlisted commands with timeout & clean stdout (no stderr mixed into JSON)
	coreObj.Set("runCmd", func(name string, args ...string) string {
		if os.Getenv("MOV_CLI_ALLOW_ALL_CMDS") != "1" && !allowedCmds[name] {
			panic(vm.NewGoError(fmt.Errorf("command '%s' is not allowed by mov-cli sandbox (set MOV_CLI_ALLOW_ALL_CMDS=1 to override)", name)))
		}
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		out, err := exec.CommandContext(ctx, name, args...).Output()
		if err != nil {
			return ""
		}
		return string(out)
	})

	// Native HTTP Request with pooled client, 15s timeout, realistic User-Agent & optional {method, headers, body}
	coreObj.Set("fetch", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			return vm.ToValue("")
		}
		targetURL := call.Argument(0).String()

		opts := fetchOptions{Method: http.MethodGet}
		if len(call.Arguments) >= 2 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			if raw, err := json.Marshal(call.Argument(1).Export()); err == nil {
				_ = json.Unmarshal(raw, &opts)
			}
		}
		if opts.Method == "" {
			opts.Method = http.MethodGet
		}

		var bodyReader io.Reader
		if opts.Body != "" {
			bodyReader = strings.NewReader(opts.Body)
		}

		req, err := http.NewRequest(opts.Method, targetURL, bodyReader)
		if err != nil {
			return vm.ToValue("")
		}
		req.Header.Set("User-Agent", defaultUserAgent)
		for k, v := range opts.Headers {
			req.Header.Set(k, v)
		}

		resp, err := sharedHTTPClient.Do(req)
		if err != nil {
			return vm.ToValue("")
		}
		defer resp.Body.Close()

		b, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024)) // 10 MiB safety cap
		if err != nil {
			return vm.ToValue("")
		}
		return vm.ToValue(string(b))
	})

	// Native HTML Parser (GoQuery)
	coreObj.Set("parseHTML", func(html string, selector string, attr string) []string {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			return nil
		}

		var results []string
		doc.Find(selector).Each(func(i int, s *goquery.Selection) {
			if attr == "text" {
				results = append(results, strings.TrimSpace(s.Text()))
			} else {
				if val, exists := s.Attr(attr); exists {
					results = append(results, val)
				}
			}
		})
		return results
	})

	vm.Set("__core", coreObj)

	if _, err := vm.RunString(string(scriptBytes)); err != nil {
		return nil, fmt.Errorf("javascript compilation error: %v", err)
	}

	return vm, nil
}

func RunJSPlugin(filepath string, query string) ([]SearchResult, error) {
	vm, err := newPluginVM(filepath)
	if err != nil {
		return nil, err
	}

	var searchFn func(string) string
	if err := vm.ExportTo(vm.Get("search"), &searchFn); err != nil {
		return nil, fmt.Errorf("plugin must export a 'search' function returning JSON string: %v", err)
	}

	var jsonOutput string
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("javascript runtime panic: %v", r)
			}
		}()
		jsonOutput = searchFn(query)
	}()

	if err != nil {
		return nil, err
	}

	var results []SearchResult
	if err := json.Unmarshal([]byte(jsonOutput), &results); err != nil {
		return nil, fmt.Errorf("failed to parse JSON from plugin: %v\nRaw output: %s", err, jsonOutput)
	}

	return results, nil
}

// ResolveStream optionally invokes a plugin's exported `resolve(url)` function
// (2nd-stage stream extraction for scrapers that need to resolve a hoster/embed URL).
// If the plugin does not export `resolve`, it returns the original URL & headers directly.
func ResolveStream(filepath string, selected SearchResult) (ResolvedStream, error) {
	vm, err := newPluginVM(filepath)
	if err != nil {
		return ResolvedStream{}, err
	}

	resolveVal := vm.Get("resolve")
	if resolveVal == nil || goja.IsUndefined(resolveVal) || goja.IsNull(resolveVal) {
		return ResolvedStream{URL: selected.URL, Headers: selected.Headers}, nil
	}

	var resolveFn func(string) string
	if err := vm.ExportTo(resolveVal, &resolveFn); err != nil {
		return ResolvedStream{URL: selected.URL, Headers: selected.Headers}, nil
	}

	var rawOut string
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("javascript resolve() panic: %v", r)
			}
		}()
		rawOut = resolveFn(selected.URL)
	}()
	if err != nil {
		return ResolvedStream{}, err
	}

	rawOut = strings.TrimSpace(rawOut)
	if rawOut == "" {
		return ResolvedStream{}, fmt.Errorf("plugin resolve() returned empty stream URL")
	}

	// Accept either a JSON object {"url": "...", "headers": {...}} or a plain URL string
	if strings.HasPrefix(rawOut, "{") {
		var resolved ResolvedStream
		if err := json.Unmarshal([]byte(rawOut), &resolved); err != nil {
			return ResolvedStream{}, fmt.Errorf("failed to parse JSON from resolve(): %v", err)
		}
		if resolved.URL == "" {
			return ResolvedStream{}, fmt.Errorf("plugin resolve() JSON missing 'url'")
		}
		return resolved, nil
	}

	return ResolvedStream{URL: rawOut, Headers: selected.Headers}, nil
}
