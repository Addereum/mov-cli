package player

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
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

// ResolveRecordPath turns an optional -o/--output flag (file or directory) into a final .mp4 (or custom) file path.
func ResolveRecordPath(outputPath, title string) (string, error) {
	safe := strings.Trim(unsafeFilenameChars.ReplaceAllString(title, "_"), "_.-")
	if safe == "" {
		safe = "stream"
	}
	if len(safe) > 64 {
		safe = safe[:64]
	}
	autoName := fmt.Sprintf("%s-%s.mp4", safe, time.Now().Format("2006-01-02_15-04-05"))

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

// PlayVideo launches MPV directly for normal playback (fast startup, full seeking, 4K),
// or uses a rock-solid yt-dlp -> io.TeeReader -> (file + mpv) pipeline when recordPath is set
// (since mpv's built-in --stream-record fails on HLS/Twitch streams).
func PlayVideo(videoURL string, headers map[string]string, quality string, audioOnly bool, recordPath string) error {
	if recordPath != "" {
		return playAndRecord(videoURL, headers, quality, audioOnly, recordPath)
	}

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

// playAndRecord streams via yt-dlp --hls-use-mpegts into BOTH a crash-safe .ts file and MPV simultaneously.
func playAndRecord(videoURL string, headers map[string]string, quality string, audioOnly bool, recordPath string) error {
	ytArgs := []string{
		"--no-warnings",
		"--hls-use-mpegts",
		"-o", "-",
	}

	if audioOnly {
		ytArgs = append(ytArgs, "-f", "bestaudio/best")
	} else {
		q := strings.TrimSpace(strings.ToLower(quality))
		if q != "" && q != "best" {
			q = strings.TrimSuffix(q, "p")
			ytArgs = append(ytArgs, "-f", fmt.Sprintf("best[height<=?%s]/bestvideo[height<=?%s]+bestaudio/best", q, q))
		}
	}

	for k, v := range headers {
		ytArgs = append(ytArgs, "--add-header", fmt.Sprintf("%s: %s", k, v))
	}
	ytArgs = append(ytArgs, videoURL)

	// Always record crash-safely to a temporary .ts file first, then remux losslessly to .mp4 via ffmpeg
	wantMp4 := strings.HasSuffix(strings.ToLower(recordPath), ".mp4")
	tsPath := recordPath
	if wantMp4 {
		tsPath = strings.TrimSuffix(recordPath, filepath.Ext(recordPath)) + ".part.ts"
	}

	outFile, err := os.Create(tsPath)
	if err != nil {
		return fmt.Errorf("failed to create recording file: %v", err)
	}

	ytdlp := exec.Command("yt-dlp", ytArgs...)
	var ytStderr bytes.Buffer
	ytdlp.Stderr = &ytStderr
	ytStdout, err := ytdlp.StdoutPipe()
	if err != nil {
		_ = outFile.Close()
		return err
	}

	mpvArgs := []string{"--force-window=immediate", "-"}
	if audioOnly {
		mpvArgs = []string{"--no-video", "-"}
	}
	mpv := exec.Command(resolveMpvPath(), mpvArgs...)
	mpvStdin, err := mpv.StdinPipe()
	if err != nil {
		_ = outFile.Close()
		return err
	}
	if audioOnly {
		mpv.Stdout = os.Stdout
		mpv.Stderr = os.Stderr
	} else {
		mpv.Stdout = io.Discard
		mpv.Stderr = io.Discard
	}

	if err := ytdlp.Start(); err != nil {
		_ = outFile.Close()
		return fmt.Errorf("failed to start yt-dlp: %v", err)
	}
	if err := mpv.Start(); err != nil {
		_ = ytdlp.Process.Kill()
		_ = ytdlp.Wait()
		_ = outFile.Close()
		return fmt.Errorf("failed to start mpv: %v", err)
	}

	// Catch Ctrl+C (SIGINT/SIGTERM) so we always flush .part.ts and remux to .mp4 cleanly!
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	// Copy yt-dlp MPEG-TS stream simultaneously to disk and to MPV
	var writtenBytes int64
	copyDone := make(chan struct{})
	go func() {
		defer close(copyDone)
		defer mpvStdin.Close()
		tee := io.TeeReader(ytStdout, outFile)
		writtenBytes, _ = io.Copy(mpvStdin, tee)
	}()

	mpvDone := make(chan error, 1)
	go func() {
		mpvDone <- mpv.Wait()
	}()

	select {
	case <-mpvDone:
		// User closed MPV window normally
	case <-sigCh:
		// User pressed Ctrl+C in terminal -> stop MPV & yt-dlp gracefully, then remux!
		fmt.Println("\n[mov-cli] ⏹️ Stopping recording cleanly...")
		_ = mpv.Process.Kill()
		<-mpvDone
	}

	_ = ytdlp.Process.Kill()
	_ = ytdlp.Wait()
	<-copyDone
	_ = outFile.Sync()
	_ = outFile.Close()

	if writtenBytes == 0 {
		_ = os.Remove(tsPath)
		errMsg := strings.TrimSpace(ytStderr.String())
		if errMsg != "" {
			return fmt.Errorf("no stream data recorded:\n%s", errMsg)
		}
		return fmt.Errorf("no stream data recorded (stream may be offline)")
	}

	if wantMp4 {
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			fmt.Println("[mov-cli] 🎞️ Remuxing recording to MP4 (lossless)...")
			ff := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", tsPath, "-c", "copy", "-movflags", "+faststart", recordPath)
			if err := ff.Run(); err == nil {
				_ = os.Remove(tsPath)
				if info, err := os.Stat(recordPath); err == nil {
					fmt.Printf("[mov-cli] ✅ Saved MP4: %s (%.2f MB)\n", recordPath, float64(info.Size())/(1024.0*1024.0))
					return nil
				}
			}
		}
		// Fallback: keep crash-safe .ts file if ffmpeg is missing or failed
		fmt.Printf("[mov-cli] ⚠️ Remux skipped; kept crash-safe TS: %s (%.2f MB)\n", tsPath, float64(writtenBytes)/(1024.0*1024.0))
		return nil
	}

	fmt.Printf("[mov-cli] ✅ Saved recording: %s (%.2f MB)\n", tsPath, float64(writtenBytes)/(1024.0*1024.0))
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
