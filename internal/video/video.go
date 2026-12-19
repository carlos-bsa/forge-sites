// Package video compresses video files with ffmpeg for the Tools page
// (0.23.0). ffmpeg comes from Ubuntu's apt (`forgesites video install`, run
// as root by the app); compressing runs as the user, so the new file is
// theirs. The presets are the commands the team already used by hand.
package video

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Format is the kind of file made.
type Format struct {
	Key, Name, Ext, Detail string
}

// Formats are the outputs offered; the first is the default.
var Formats = []Format{
	{"mp4", "MP4 (H.264)", ".mp4", "Plays everywhere. Best for most site videos."},
	{"webm", "WebM (VP9)", ".webm", "Smaller files for modern browsers, good for hero loops. Slower to make."},
}

// Quality levels: the CRF used for each format (lower is better and bigger).
var Qualities = []struct {
	Key, Name string
	CRF       map[string]int
}{
	{"high", "High quality", map[string]int{"mp4": 20, "webm": 31}},
	{"balanced", "Balanced", map[string]int{"mp4": 23, "webm": 35}},
	{"small", "Smallest file", map[string]int{"mp4": 28, "webm": 40}},
}

// Widths offered as a largest width (0 keeps the original size).
var Widths = []int{0, 2560, 1920, 1280, 854}

// Options is one compression.
type Options struct {
	Format   string // mp4 or webm
	Quality  string // high, balanced or small
	NoAudio  bool   // drop the sound (background and hero videos)
	MaxWidth int    // scale down to this width, never up; 0 keeps the size
}

// Exts are the files the picker offers.
var Exts = []string{".mp4", ".webm", ".mov", ".m4v", ".mkv", ".avi", ".wmv", ".mpg", ".mpeg", ".ogv"}

func formatOf(key string) (Format, bool) {
	for _, f := range Formats {
		if f.Key == key {
			return f, true
		}
	}
	return Format{}, false
}

func crfOf(quality, format string) (int, bool) {
	for _, q := range Qualities {
		if q.Key == quality {
			return q.CRF[format], true
		}
	}
	return 0, false
}

// Args are ffmpeg's arguments to compress in into out.
func Args(in, out string, o Options) ([]string, error) {
	f, ok := formatOf(o.Format)
	if !ok {
		return nil, fmt.Errorf("unknown format %q (mp4 or webm)", o.Format)
	}
	crf, ok := crfOf(o.Quality, o.Format)
	if !ok {
		return nil, fmt.Errorf("unknown quality %q (high, balanced or small)", o.Quality)
	}
	if o.MaxWidth < 0 || o.MaxWidth%2 != 0 {
		return nil, fmt.Errorf("width must be an even number")
	}
	// -nostdin: never wait for a key; -y: out was checked (or chosen) by the caller.
	args := []string{"-hide_banner", "-nostdin", "-y", "-i", in}
	if o.MaxWidth > 0 {
		// Only ever smaller, and even sizes (yuv420p needs them).
		args = append(args, "-vf", fmt.Sprintf("scale='if(gt(iw,%d),%d,trunc(iw/2)*2)':-2", o.MaxWidth, o.MaxWidth))
	} else if f.Key == "mp4" {
		// H.264 in yuv420p needs even sizes; a phone or screen recording can be odd.
		args = append(args, "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2")
	}
	switch f.Key {
	case "mp4":
		args = append(args, "-c:v", "libx264", "-preset", "slow", "-crf", strconv.Itoa(crf),
			"-profile:v", "high", "-level", "4.2", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
		if o.NoAudio {
			args = append(args, "-an")
		} else {
			args = append(args, "-c:a", "aac", "-b:a", "128k")
		}
	case "webm":
		args = append(args, "-c:v", "libvpx-vp9", "-crf", strconv.Itoa(crf), "-b:v", "0", "-row-mt", "1")
		if o.NoAudio {
			args = append(args, "-an")
		} else {
			args = append(args, "-c:a", "libopus", "-b:a", "128k")
		}
	}
	return append(args, out), nil
}

// OutputPath is where a compressed copy of in goes: next to it, named
// <name>-optimized<ext>, then -optimized-2 and so on while a file has that
// name. exists reports whether a path is taken (os.Stat on the caller's side,
// so the Windows app can check a Windows path).
func OutputPath(in, ext string, exists func(string) bool) string {
	dir, base := filepath.Split(in)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	for i := 1; ; i++ {
		suffix := "-optimized"
		if i > 1 {
			suffix += "-" + strconv.Itoa(i)
		}
		p := dir + name + suffix + ext
		if p != in && !exists(p) {
			return p
		}
	}
}

// Ext is the extension made by a format.
func Ext(format string) string {
	if f, ok := formatOf(format); ok {
		return f.Ext
	}
	return ".mp4"
}

// Status is `forgesites video status --json`.
type Status struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// GetStatus checks for ffmpeg and ffprobe.
func GetStatus() Status {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return Status{}
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return Status{}
	}
	out, err := exec.Command("ffmpeg", "-hide_banner", "-version").Output()
	if err != nil {
		return Status{}
	}
	v := strings.SplitN(string(out), "\n", 2)[0] // "ffmpeg version 6.1.1-3ubuntu5 Copyright..."
	if f := strings.Fields(v); len(f) >= 3 {
		v = f[2]
	}
	return Status{Installed: true, Version: v}
}

// Duration is the length of a video, from ffprobe (0 when unknown).
func Duration(in string) time.Duration {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", in).Output()
	if err != nil {
		return 0
	}
	s, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return time.Duration(s * float64(time.Second))
}

// Compress runs ffmpeg and writes progress lines to w ("Compressing 42% ·
// 0:12 of 0:30", each ended by "\r" so the app's log rewrites the line).
// A half-made file is removed when ffmpeg fails or ctx is cancelled.
func Compress(ctx context.Context, in, out string, o Options, w io.Writer) error {
	if _, err := os.Stat(in); err != nil {
		return err
	}
	if in == out {
		return errors.New("the new file can't replace the original")
	}
	args, err := Args(in, out, o)
	if err != nil {
		return err
	}
	total := Duration(in)
	// Progress goes to stdout as key=value lines; errors to stderr.
	args = append([]string{"-progress", "pipe:1", "-nostats", "-loglevel", "error"}, args...)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || k != "out_time_us" {
			continue
		}
		us, err := strconv.ParseInt(v, 10, 64)
		if err != nil || us < 0 {
			continue
		}
		fmt.Fprint(w, progressLine(time.Duration(us)*time.Microsecond, total)+"\r")
	}
	if err := cmd.Wait(); err != nil {
		_ = os.Remove(out)
		if ctx.Err() != nil {
			return errors.New("cancelled")
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return fmt.Errorf("ffmpeg: %v", err)
		}
		return fmt.Errorf("ffmpeg: %s", lastLines(msg, 6))
	}
	fmt.Fprintln(w, progressLine(total, total))
	return nil
}

func progressLine(done, total time.Duration) string {
	if total <= 0 {
		return "Compressing · " + clock(done)
	}
	pct := int(done * 100 / total)
	pct = min(max(pct, 0), 100)
	return fmt.Sprintf("Compressing %d%% · %s of %s", pct, clock(min(done, total)), clock(total))
}

// ParseProgress reads the percentage back from a progress line.
func ParseProgress(line string) (int, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Compressing ")
	if !ok {
		return 0, false
	}
	n, _, ok := strings.Cut(rest, "%")
	if !ok {
		return 0, false
	}
	p, err := strconv.Atoi(n)
	return p, err == nil
}

func clock(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// Size is a file size for people (12.3 MB).
func Size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// Saved is the result line: "12.3 MB -> 3.1 MB (75% smaller)".
func Saved(before, after int64) string {
	s := Size(before) + " -> " + Size(after)
	if before > 0 {
		pct := int((before - after) * 100 / before)
		switch {
		case pct > 0:
			s += fmt.Sprintf(" (%d%% smaller)", pct)
		case pct < 0:
			s += fmt.Sprintf(" (%d%% larger)", -pct)
		}
	}
	return s
}
