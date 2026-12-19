package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"forgesites/internal/setup"
	"forgesites/internal/video"
)

const videoUsage = `usage:
  forgesites video status [--json]         whether ffmpeg is installed
  forgesites video install                 install ffmpeg with apt (as root)
  forgesites video compress <file> [--format mp4|webm] [--quality high|balanced|small]
                            [--no-audio] [--width 1920] [--out <file>]
                                        make a smaller copy next to the file
                                        (<name>-optimized.mp4 unless --out)
  forgesites video cancel                  stop the compression that is running`

func videoCmd(root string, args []string) error {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println(videoUsage)
		return nil
	}
	pidFile := filepath.Join(root, "video.pid")
	switch args[0] {
	case "status":
		st := video.GetStatus()
		if len(args) == 2 && args[1] == "--json" {
			out, _ := json.Marshal(st)
			fmt.Println(string(out))
			return nil
		}
		if !st.Installed {
			fmt.Println("ffmpeg isn't installed (forgesites video install)")
			return nil
		}
		fmt.Println("ffmpeg", st.Version)
		return nil
	case "install":
		if video.GetStatus().Installed {
			fmt.Println("ffmpeg is already installed.")
			return nil
		}
		if err := setup.AptInstall([]string{"ffmpeg"}); err != nil {
			return err
		}
		fmt.Println("ffmpeg is ready.")
		return nil
	case "cancel":
		b, err := os.ReadFile(pidFile)
		if err != nil {
			return errors.New("no compression is running")
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 1 {
			return errors.New("no compression is running")
		}
		return syscall.Kill(pid, syscall.SIGTERM)
	case "compress":
		return videoCompress(pidFile, args[1:])
	}
	return errors.New(videoUsage)
}

func videoCompress(pidFile string, args []string) error {
	fs := flag.NewFlagSet("video compress", flag.ContinueOnError)
	format := fs.String("format", "mp4", "mp4 or webm")
	quality := fs.String("quality", "balanced", "high, balanced or small")
	noAudio := fs.Bool("no-audio", false, "drop the sound")
	width := fs.Int("width", 0, "largest width (0 keeps the size)")
	out := fs.String("out", "", "the new file")
	// The file may come before the flags.
	var in string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		in, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return errors.New(videoUsage)
	}
	if in == "" && fs.NArg() == 1 {
		in = fs.Arg(0)
	} else if in == "" || fs.NArg() != 0 {
		return errors.New(videoUsage)
	}
	if !video.GetStatus().Installed {
		return errors.New("ffmpeg isn't installed (forgesites video install)")
	}
	in, err := filepath.Abs(in)
	if err != nil {
		return err
	}
	before, err := os.Stat(in)
	if err != nil {
		return err
	}
	if *out == "" {
		*out = video.OutputPath(in, video.Ext(*format), func(p string) bool { _, err := os.Stat(p); return err == nil })
	} else if *out, err = filepath.Abs(*out); err != nil {
		return err
	}
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o644)
	defer os.Remove(pidFile)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	fmt.Println("== Compressing " + filepath.Base(in))
	fmt.Println("Saving as " + *out)
	opts := video.Options{Format: *format, Quality: *quality, NoAudio: *noAudio, MaxWidth: *width}
	if err := video.Compress(ctx, in, *out, opts, os.Stdout); err != nil {
		return err
	}
	after, err := os.Stat(*out)
	if err != nil {
		return err
	}
	fmt.Println("Done: " + video.Saved(before.Size(), after.Size()))
	return nil
}
