package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/paranoidi/paras-commander/internal/cmdrun"
)

// maxFFprobeJSONBytes bounds ffprobe -of json stdout. Format+streams metadata is
// typically a few KB; this is a safety net, not a typical-size target.
const maxFFprobeJSONBytes = 1 << 20

// maxFFmpegFramePNGBytes bounds one extracted PNG frame. Scale-at-extract keeps
// frames near the grid tile size; this rejects a runaway encode before decode.
const maxFFmpegFramePNGBytes = 8 << 20

type lowPriorityKey struct{}

// WithLowPriority returns ctx marked so that the ffprobe and ffmpeg processes run under it get the
// lowest CPU and disk priority.
func WithLowPriority(ctx context.Context) context.Context {
	return context.WithValue(ctx, lowPriorityKey{}, true)
}

// lowPriority is the nice / ionice prefix of a WithLowPriority run, without the tools this machine
// lacks.
var lowPriority = sync.OnceValue(func() cmdrun.Priority {
	var p cmdrun.Priority
	if _, err := exec.LookPath("nice"); err == nil {
		p.Nice = 19
	}
	if _, err := exec.LookPath("ionice"); err == nil {
		p.IOArgs, _ = cmdrun.ParseIONice("idle")
	}
	return p
})

// ffCommand builds the command for tool, at low priority when ctx asks for it.
func ffCommand(ctx context.Context, tool string, args ...string) *exec.Cmd {
	argv := append([]string{tool}, args...)
	if ctx.Value(lowPriorityKey{}) != nil {
		argv = lowPriority().Wrap(argv)
	}
	return exec.CommandContext(ctx, argv[0], argv[1:]...)
}

// ffprobeJSON runs ffprobe and returns the JSON document (format + streams). A nil ctx runs
// unbounded (context.Background()).
func ffprobeJSON(ctx context.Context, path string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := ffCommand(ctx, "ffprobe", "-v", "error", "-show_format", "-show_streams", "-of", "json", path)
	stdout := cmdrun.CappedWriter{Max: maxFFprobeJSONBytes}
	stderr := cmdrun.CappedWriter{Max: maxFFprobeJSONBytes}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if stdout.Trimmed {
		return "", fmt.Errorf("ffprobe metadata too large")
	}
	if err != nil {
		// The last stderr line is ffprobe's verdict, "<path>: <reason>"; the ones above are decoder noise.
		lines := strings.Split(strings.TrimSpace(string(stderr.Data)), "\n")
		if reason := strings.TrimPrefix(lines[len(lines)-1], path+": "); reason != "" {
			return "", errors.New(reason)
		}
		return "", err
	}
	return string(stdout.Data), nil
}

// ffmpegFramePNG seeks to timeSec and writes one 8-bit RGB PNG frame to stdout. maxW and maxH,
// when both >= 1, scale the frame to fit that box, preserving aspect. A nil ctx runs unbounded
// (context.Background()). Truncated stdout is rejected, not returned.
func ffmpegFramePNG(ctx context.Context, videoPath string, timeSec float64, maxW, maxH int) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	args := []string{
		"-ss", strconv.FormatFloat(timeSec, 'f', -1, 64),
		"-i", videoPath,
	}
	if maxW >= 1 && maxH >= 1 {
		args = append(args, "-vf", fmt.Sprintf(
			"scale=%d:%d:force_original_aspect_ratio=decrease", maxW, maxH))
	}
	// image2pipe is required for stdout; plain image2 exits 0 with an empty pipe.
	// rgb24: 10-bit sources otherwise yield 16-bit PNGs, several times larger.
	args = append(args, "-pix_fmt", "rgb24", "-f", "image2pipe", "-vframes", "1", "-vcodec", "png", "pipe:")
	cmd := ffCommand(ctx, "ffmpeg", args...)
	stdout := cmdrun.CappedWriter{Max: maxFFmpegFramePNGBytes}
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	err := cmd.Run()
	if stdout.Trimmed {
		return nil, fmt.Errorf("ffmpeg frame too large")
	}
	if err != nil {
		return nil, err
	}
	return stdout.Data, nil
}
