package player

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var unsafeFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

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

func defaultDownloadDir() string {
	home, _ := os.UserHomeDir()
	dlDir := filepath.Join(home, "Downloads")
	if _, err := os.Stat(dlDir); err == nil {
		return dlDir
	}
	return "."
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// ResolveRecordPath turns an optional -o/--output flag (file or directory) into a concrete .ts file path.
func ResolveRecordPath(outputPath, title string) (string, error) {
	safe := strings.Trim(unsafeFilenameChars.ReplaceAllString(title, "_"), "_.-")
	if safe == "" {
		safe = "stream"
	}
	if len(safe) > 64 {
		safe = safe[:64]
	}
	autoName := fmt.Sprintf("%s-%s.ts", safe, time.Now().Format("2006-01-02_15-04-05"))

	if strings.TrimSpace(outputPath) == "" {
		return filepath.Join(defaultDownloadDir(), autoName), nil
	}

	p := expandHome(strings.TrimSpace(outputPath))
	if strings.HasSuffix(p, string(os.PathSeparator)) || strings.HasSuffix(p, "/") {
		if err := os.MkdirAll(p, 0755); err != nil {
			return "", err
		}
		return filepath.Join(p, autoName), nil
	}

	if info, err := os.Stat(p); err == nil && info.IsDir() {
		return filepath.Join(p, autoName), nil
	}

	// Treat as explicit file path; ensure parent dir exists
	if parent := filepath.Dir(p); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0755); err != nil {
			return "", err
		}
	}
	return p, nil
}

// PlayVideo launches MPV directly with the target URL so MPV handles yt-dlp
// natively (fast startup, full seeking, adaptive 1080p/4K, resume position on quit,
// and optional simultaneous live recording via --stream-record).
func PlayVideo(videoURL string, headers map[string]string, quality string, audioOnly bool, recordPath string) error {
	mpvPath := resolveMpvPath()

	args := []string{
		"--ytdl=yes",
		"--ytdl-raw-options=no-warnings=",
		"--save-position-on-quit",
	}

	if recordPath != "" {
		args = append(args, "--stream-record="+recordPath)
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

// DownloadVideo downloads/records the selected stream via yt-dlp with crash-safe --hls-use-mpegts.
func DownloadVideo(videoURL string, headers map[string]string, quality string, audioOnly bool, outputPath string) error {
	args := []string{
		"--no-warnings",
		"--hls-use-mpegts",
	}

	targetDesc := defaultDownloadDir()
	if strings.TrimSpace(outputPath) == "" {
		args = append(args, "-P", targetDesc, "-o", "%(title)s.%(ext)s")
	} else {
		p := expandHome(strings.TrimSpace(outputPath))
		if strings.HasSuffix(p, string(os.PathSeparator)) || strings.HasSuffix(p, "/") {
			if err := os.MkdirAll(p, 0755); err != nil {
				return err
			}
			args = append(args, "-P", p, "-o", "%(title)s.%(ext)s")
			targetDesc = p
		} else if info, err := os.Stat(p); err == nil && info.IsDir() {
			args = append(args, "-P", p, "-o", "%(title)s.%(ext)s")
			targetDesc = p
		} else {
			if parent := filepath.Dir(p); parent != "" && parent != "." {
				if err := os.MkdirAll(parent, 0755); err != nil {
					return err
				}
			}
			args = append(args, "-o", p)
			targetDesc = p
		}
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

	fmt.Printf("[mov-cli] 💾 Downloading/Recording to %s...\n", targetDesc)
	return cmd.Run()
}
