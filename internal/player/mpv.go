package player

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func resolveMpvPath() string {
	mpvPath := "mpv"
	if runtime.GOOS == "windows" {
		home, _ := os.UserHomeDir()
		portableMpv := filepath.Join(home, "Desktop", "mov", "mpv", "mpv.exe")
		if _, err := os.Stat(portableMpv); err == nil {
			mpvPath = portableMpv
		}
	}
	return mpvPath
}

// PlayVideo launches MPV directly with the target URL so MPV handles yt-dlp
// natively (faster startup, full seeking, adaptive 1080p/4K, hardware decode,
// and zero zombie yt-dlp pipe processes).
func PlayVideo(videoURL string, headers map[string]string, quality string) error {
	mpvPath := resolveMpvPath()

	args := []string{
		"--force-window=immediate",
		"--ytdl=yes",
		"--ytdl-raw-options=no-warnings=",
	}

	// Optional quality cap (e.g. "1080", "720", "480", or "best")
	q := strings.TrimSpace(strings.ToLower(quality))
	if q != "" && q != "best" {
		q = strings.TrimSuffix(q, "p")
		args = append(args, fmt.Sprintf("--ytdl-format=bestvideo[height<=?%s]+bestaudio/best[height<=?%s]/best", q, q))
	}

	// Forward optional HTTP headers (e.g. Referer / User-Agent from custom scrapers)
	if len(headers) > 0 {
		var hdrFields []string
		for k, v := range headers {
			if strings.EqualFold(k, "referer") {
				args = append(args, "--referrer="+v)
			} else if strings.EqualFold(k, "user-agent") {
				args = append(args, "--user-agent="+v)
			} else {
				hdrFields = append(hdrFields, fmt.Sprintf("%s: %s", k, v))
			}
		}
		if len(hdrFields) > 0 {
			args = append(args, "--http-header-fields="+strings.Join(hdrFields, ","))
		}
	}

	args = append(args, videoURL)

	mpv := exec.Command(mpvPath, args...)
	var stderrBuf bytes.Buffer
	mpv.Stderr = &stderrBuf

	if err := mpv.Run(); err != nil {
		errMsg := strings.TrimSpace(stderrBuf.String())
		if errMsg != "" {
			return fmt.Errorf("mpv exited with error: %v\n%s", err, errMsg)
		}
		return fmt.Errorf("failed to run mpv: %v", err)
	}

	return nil
}
