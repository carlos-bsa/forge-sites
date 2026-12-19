package video

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestArgsMatchTheTeamsCommands(t *testing.T) {
	got, err := Args("in.mp4", "out.mp4", Options{Format: "mp4", Quality: "balanced"})
	if err != nil {
		t.Fatal(err)
	}
	want := "-hide_banner -nostdin -y -i in.mp4 -vf scale=trunc(iw/2)*2:trunc(ih/2)*2 -c:v libx264 -preset slow -crf 23 -profile:v high -level 4.2 -pix_fmt yuv420p -movflags +faststart -c:a aac -b:a 128k out.mp4"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("mp4:\n got %s\nwant %s", s, want)
	}
	got, _ = Args("in.webm", "out.webm", Options{Format: "webm", Quality: "balanced", NoAudio: true})
	want = "-hide_banner -nostdin -y -i in.webm -c:v libvpx-vp9 -crf 35 -b:v 0 -row-mt 1 -an out.webm"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("webm:\n got %s\nwant %s", s, want)
	}
	got, _ = Args("a", "b", Options{Format: "mp4", Quality: "small", MaxWidth: 1280})
	if s := strings.Join(got, " "); !strings.Contains(s, "-crf 28") || !strings.Contains(s, "scale='if(gt(iw,1280),1280,trunc(iw/2)*2)':-2") {
		t.Errorf("small/1280: %s", s)
	}
	for _, o := range []Options{{Format: "gif", Quality: "high"}, {Format: "mp4", Quality: "x"}, {Format: "mp4", Quality: "high", MaxWidth: 1281}} {
		if _, err := Args("a", "b", o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

func TestOutputPath(t *testing.T) {
	taken := map[string]bool{"/v/Hero Loop V1-optimized.mp4": true}
	exists := func(p string) bool { return taken[p] }
	if got := OutputPath("/v/clip.webm", ".mp4", exists); got != "/v/clip-optimized.mp4" {
		t.Errorf("got %s", got)
	}
	if got := OutputPath("/v/Hero Loop V1.webm", ".mp4", exists); got != "/v/Hero Loop V1-optimized-2.mp4" {
		t.Errorf("got %s", got)
	}
}

func TestProgress(t *testing.T) {
	l := progressLine(12e9, 30e9)
	if l != "Compressing 40% · 0:12 of 0:30" {
		t.Errorf("got %q", l)
	}
	if p, ok := ParseProgress(l + "\r"); !ok || p != 40 {
		t.Errorf("parse: %d %v", p, ok)
	}
	if _, ok := ParseProgress("Saving as x"); ok {
		t.Error("parsed a non-progress line")
	}
	if s := Saved(10<<20, 2621440); s != "10.0 MB -> 2.5 MB (75% smaller)" {
		t.Errorf("saved: %s", s)
	}
}

// TestCompress runs the real ffmpeg on a generated clip when it is installed.
func TestCompress(t *testing.T) {
	if !GetStatus().Installed {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "clip one.mp4")
	gen := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=1281x721:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=duration=2", "-c:v", "mpeg4", "-q:v", "1", "-c:a", "aac", in)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("can't make a test clip: %v %s", err, out)
	}
	for _, o := range []Options{
		{Format: "mp4", Quality: "balanced", MaxWidth: 640},
		{Format: "webm", Quality: "small", NoAudio: true, MaxWidth: 640},
		{Format: "mp4", Quality: "high"}, // odd size kept, made even
	} {
		out := OutputPath(in, Ext(o.Format), func(p string) bool { _, err := os.Stat(p); return err == nil })
		if err := Compress(context.Background(), in, out, o, io.Discard); err != nil {
			t.Fatalf("%+v: %v", o, err)
		}
		probe, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name,width", "-of", "csv=p=0", out).Output()
		want := ",640"
		if o.MaxWidth == 0 {
			want = ",1280"
		}
		if s := strings.TrimSpace(string(probe)); !strings.Contains(s, want) {
			t.Errorf("%s: %s", filepath.Base(out), s)
		}
		if Duration(out) <= 0 {
			t.Errorf("%s: no duration", out)
		}
	}
	// A failing run removes its half-made file.
	bad := filepath.Join(dir, "bad.mp4")
	os.WriteFile(bad, []byte("not a video"), 0o644)
	out := filepath.Join(dir, "bad-optimized.mp4")
	if err := Compress(context.Background(), bad, out, Options{Format: "mp4", Quality: "high"}, io.Discard); err == nil {
		t.Error("no error for a broken file")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("half-made file left behind")
	}
}
