# Plugin API Documentation

Welcome to the `mov-cli` V5 plugin engine! Plugins are written in pure JavaScript (ES5.1) and run natively inside our embedded Go VM (`goja`).

You **do not** need Python, Node.js, or external libraries. Fast native Go bindings are exposed via the `__core` object.

## 1. Required: `search(query)`
Every plugin **must** define a `search(query)` function. It receives the user's search string and returns a JSON-encoded array of `{ title, url, headers? }` objects.

```javascript
function search(query) {
    var results = [
        { title: "Result 1", url: "https://example.com/watch?v=1" },
        {
            title: "Result 2",
            url: "https://example.com/stream.m3u8",
            headers: { "Referer": "https://example.com/" }
        }
    ];
    return JSON.stringify(results);
}
```

## 2. Optional 2nd Stage: `resolve(url)`
For scrapers where search results point to an intermediate detail/embed page instead of a playable stream URL, export an optional `resolve(url)` function. It runs **after** the user picks a result and may return either a plain URL string or a JSON object `{ "url": "...", "headers": { ... } }`:

```javascript
function resolve(pageUrl) {
    var html = __core.fetch(pageUrl);
    var src = __core.parseHTML(html, "video source", "src")[0];
    return JSON.stringify({
        url: src,
        headers: { "Referer": pageUrl }
    });
}
```

## 3. The `__core` API

### `__core.fetch(url, options?)`
Performs a pooled native HTTP request with a 15-second timeout, realistic desktop `User-Agent`, and 10 MiB response safety cap.
- **Parameters**:
  - `url` (`string`): Target URL.
  - `options` (`object`, optional): `{ method: "GET" | "POST", headers: { ... }, body: "..." }`
- **Returns**: `string` (response body, or `""` on error).

### `__core.parseHTML(html, selector, attribute)`
Parses HTML natively in Go via GoQuery.
- **Parameters**:
  - `html` (`string`): Raw HTML string.
  - `selector` (`string`): CSS selector (e.g., `.movie-title`, `a.link`).
  - `attribute` (`string`): Attribute name (e.g., `href`, `src`) or `"text"` for trimmed inner text.
- **Returns**: `Array` of strings.

### `__core.runCmd(command, ...args)`
Executes an allowlisted external binary with a 20-second timeout and returns clean `stdout` (without mixing `stderr` warnings into JSON).
- **Allowlisted binaries**: `yt-dlp`, `curl`, `ffmpeg`, `ffprobe` *(set `MOV_CLI_ALLOW_ALL_CMDS=1` to override locally)*.
- **Returns**: `string` (`stdout`).
