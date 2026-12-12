// plugins/mediathek.js
// Searches ARD, ZDF, ARTE, 3sat, BR, WDR, NDR, Phoenix via the public MediathekViewWeb API

function formatDuration(secs) {
    if (!secs || isNaN(secs)) return "";
    var s = Math.floor(secs);
    var h = Math.floor(s / 3600);
    var m = Math.floor((s % 3600) / 60);
    var rem = s % 60;
    var pad = function (n) { return n < 10 ? "0" + n : "" + n; };
    return h > 0 ? (h + ":" + pad(m) + ":" + pad(rem)) : (m + ":" + pad(rem));
}

function search(query) {
    var payload = JSON.stringify({
        queries: [{ fields: ["title", "topic"], query: query }],
        sortBy: "timestamp",
        sortOrder: "desc",
        future: false,
        offset: 0,
        size: 20
    });

    var raw = __core.fetch("https://mediathekviewweb.de/api/query", {
        method: "POST",
        headers: {
            "Content-Type": "text/plain; charset=utf-8"
        },
        body: payload
    });

    if (!raw || raw.trim() === "") {
        throw new Error("Empty response from MediathekViewWeb API.");
    }

    var parsed = JSON.parse(raw);
    var items = (parsed && parsed.result && parsed.result.results) ? parsed.result.results : [];
    var results = [];

    for (var i = 0; i < items.length; i++) {
        var it = items[i];
        var streamUrl = it.url_video_hd || it.url_video || it.url_video_low;
        if (!streamUrl || !it.title) continue;

        var channel = it.channel || "Mediathek";
        var topic = it.topic ? (it.topic + " – ") : "";
        var dur = formatDuration(it.duration);
        var label = "[" + channel + "] " + topic + it.title + (dur ? (" [" + dur + "]") : "");

        results.push({
            title: label,
            url: streamUrl
        });
    }

    return JSON.stringify(results);
}
