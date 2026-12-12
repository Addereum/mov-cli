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
// natively (fast startup, full seeking, adaptive 1080p/4K, resume position on quit).
func PlayVideo(videoURL string, headers map[string]string, quality string, audioOnly bool) error {
	mpvPath := resolveMpvPath()

	args := []string{
		"--ytdl=yes",
		"--ytdl-raw-options=no-warnings=",
		"--save-position-on-quit",
	}

	if audioOnly {
		args = append(args, "--no-video", "--ytdl-format=bestaudio/best")
	} else {
		args = append(args, "--force-window=immediate")
		q := strings.TrimSpace(strings.ToLower(quality))
		if q != "" && q != "best" {
			q = strings.TrimSuffix(q, "p")
			args = append(args, fmt.Sprintf("--ytdl-format=bestvideo[height<=?%s]+bestaudio/best[height<=?%s]/best", q, q))
		}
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
	if audioOnly {
		// Show interactive terminal playback progress/controls in audio-only mode
		mpv.Stdin = os.Stdin
		mpv.Stdout = os.Stdout
		mpv.Stderr = os.Stderr
		if err := mpv.Run(); err != nil {
			return fmt.Errorf("failed to run mpv (audio): %v", err)
		}
		return nil
	}

	var outBuf bytes.Buffer
	mpv.Stdout = &outBuf
	mpv.Stderr = &outBuf
	if err := mpv.Run(); err != nil {
		// Extract the most helpful error line from mpv/ytdl_hook output
		var errLines []string
		for _, line := range strings.Split(outBuf.String(), "\n") {
			t := strings.TrimSpace(line)
			if strings.Contains(t, "ERROR:") || strings.Contains(t, "Failed to") || strings.Contains(t, "Exiting...") {
				errLines = append(errLines, t)
			}
		}
		if len(errLines) > 0 {
			return fmt.Errorf("%s", strings.Join(errLines, "\n"))
		}
		errMsg := strings.TrimSpace(outBuf.String())
		if errMsg != "" {
			return fmt.Errorf("mpv exited with error: %v\n%s", err, errMsg)
		}
		return fmt.Errorf("failed to run mpv: %v", err)
	}

	return nil
}

// DownloadVideo downloads the selected stream via yt-dlp with live progress.
func DownloadVideo(videoURL string, headers map[string]string, quality string, audioOnly bool) error {
	home, _ := os.UserHomeDir()
	dlDir := filepath.Join(home, "Downloads")
	if _, err := os.Stat(dlDir); err != nil {
		dlDir = "."
	}

	args := []string{
		"--no-warnings",
		"-P", dlDir,
		"-o", "%(title)s.%(ext)s",
	}

	if audioOnly {
		args = append(args, "-f", "bestaudio/best", "-x", "--audio-format", "mp3")
	} else {
		q := strings.TrimSpace(strings.ToLower(quality))
		if q != "" && q != "best" {
			q = strings.TrimSuffix(q, "p")
			args = append(args, "-f", fmt.Sprintf("bestvideo[height<=?%s]+bestaudio/best[height<=?%s]/best", q, q))
		}
	}

	for k, v := range headers {
		args = append(args, "--add-header", fmt.Sprintf("%s: %s", k, v))
	}
	args = append(args, videoURL)

	cmd := exec.Command("yt-dlp", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	fmt.Printf("[mov-cli] 💾 Downloading into %s...\n", dlDir)
	return cmd.Run()
}
