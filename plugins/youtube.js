// plugins/youtube.js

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
    // --flat-playlist avoids fetching every single video page (~10x faster search!)
    var rawOutput = __core.runCmd(
        "yt-dlp",
        "--flat-playlist",
        "--dump-json",
        "--no-warnings",
        "--no-playlist",
        "ytsearch10:" + query
    );

    if (!rawOutput || rawOutput.trim() === "") {
        throw new Error("No output from yt-dlp or error occurred.");
    }

    var lines = rawOutput.trim().split("\n");
    var results = [];

    for (var i = 0; i < lines.length; i++) {
        var line = lines[i].trim();
        if (line.length === 0) continue;

        try {
            var data = JSON.parse(line);
            if (data.id && data.title) {
                var channel = data.channel || data.uploader || "Unknown";
                var dur = formatDuration(data.duration);
                var label = data.title + " ~ " + channel + (dur ? (" [" + dur + "]") : "");
                results.push({
                    title: label,
                    url: data.webpage_url || data.url || ("https://www.youtube.com/watch?v=" + data.id)
                });
            }
        } catch (e) {
            // ignore non-json lines
        }
    }

    return JSON.stringify(results);
}
