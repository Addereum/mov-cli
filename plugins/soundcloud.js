// plugins/soundcloud.js
// Fast SoundCloud search via yt-dlp --flat-playlist (great with `mov-cli -a -s soundcloud <query>`)

function formatDuration(secs) {
    if (!secs || isNaN(secs)) return "";
    var s = Math.floor(secs);
    var m = Math.floor(s / 60);
    var rem = s % 60;
    return m + ":" + (rem < 10 ? "0" + rem : "" + rem);
}

function search(query) {
    var raw = __core.runCmd(
        "yt-dlp",
        "--flat-playlist",
        "--dump-json",
        "--no-warnings",
        "scsearch12:" + query
    );

    if (!raw || raw.trim() === "") {
        throw new Error("No output from yt-dlp SoundCloud search.");
    }

    var lines = raw.trim().split("\n");
    var results = [];

    for (var i = 0; i < lines.length; i++) {
        var line = lines[i].trim();
        if (!line) continue;
        try {
            var data = JSON.parse(line);
            if (data.title && (data.url || data.webpage_url)) {
                var artist = data.uploader || data.channel || "SoundCloud";
                var dur = formatDuration(data.duration);
                results.push({
                    title: data.title + " ~ " + artist + (dur ? (" [" + dur + "]") : ""),
                    url: data.webpage_url || data.url
                });
            }
        } catch (e) {}
    }

    return JSON.stringify(results);
}
