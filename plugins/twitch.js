// plugins/twitch.js
// Checks live status (title, game, viewers) via Twitch GQL (~40ms) + fetches recent VODs via yt-dlp

function checkLiveStatus(slug) {
    var safeSlug = slug.replace(/[^a-zA-Z0-9_]/g, "");
    var body = JSON.stringify({
        query: 'query{user(login:"' + safeSlug + '"){stream{title viewersCount game{name}}}}'
    });
    var raw = __core.fetch("https://gql.twitch.tv/gql", {
        method: "POST",
        headers: {
            "Client-ID": "kimne78kx3ncx6brgo4mv6wki5h1ko",
            "Content-Type": "application/json"
        },
        body: body
    });
    if (!raw) return null;
    try {
        var parsed = JSON.parse(raw);
        if (parsed && parsed.data && parsed.data.user && parsed.data.user.stream) {
            return parsed.data.user.stream;
        }
    } catch (e) {}
    return null;
}

function search(query) {
    var clean = query.trim().replace(/^@/, "");
    if (!clean) {
        throw new Error("Please enter a Twitch channel name.");
    }

    var slug = clean.split(/\s+/)[0].toLowerCase();
    var stream = checkLiveStatus(slug);
    var results = [];

    if (stream) {
        var game = (stream.game && stream.game.name) ? stream.game.name : "Live";
        var viewers = (typeof stream.viewersCount === "number") ? (stream.viewersCount + " Viewer") : "";
        var meta = viewers ? (game + " • " + viewers) : game;
        var title = stream.title ? (" — " + stream.title) : "";
        results.push({
            title: "● LIVE [" + meta + "] twitch.tv/" + slug + title,
            url: "https://www.twitch.tv/" + slug
        });
    } else {
        results.push({
            title: "○ OFFLINE • twitch.tv/" + slug,
            url: "https://www.twitch.tv/" + slug
        });
    }

    // Fetch recent VODs for that channel via fast --flat-playlist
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
