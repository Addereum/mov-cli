// plugins/twitch.js
// Play live Twitch channels or list recent VODs for a channel via yt-dlp

function search(query) {
    var clean = query.trim().replace(/^@/, "");
    if (!clean) {
        throw new Error("Please enter a Twitch channel name.");
    }

    // 1. Direct Live Channel entry (instant!)
    var slug = clean.split(/\s+/)[0].toLowerCase();
    var results = [
        {
            title: "[LIVE] twitch.tv/" + slug,
            url: "https://www.twitch.tv/" + slug
        }
    ];

    // 2. Also fetch recent VODs for that channel via fast --flat-playlist
    var raw = __core.runCmd(
        "yt-dlp",
        "--flat-playlist",
        "--dump-json",
        "--no-warnings",
        "--playlist-end", "10",
        "https://www.twitch.tv/" + slug + "/videos"
    );

    if (raw && raw.trim() !== "") {
        var lines = raw.trim().split("\n");
        for (var i = 0; i < lines.length; i++) {
            var line = lines[i].trim();
            if (!line) continue;
            try {
                var data = JSON.parse(line);
                if (data.title && (data.url || data.webpage_url)) {
                    results.push({
                        title: "[VOD] " + data.title,
                        url: data.webpage_url || data.url
                    });
                }
            } catch (e) {}
        }
    }

    return JSON.stringify(results);
}
