package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// Decode starts a video at a time and waits for its first picture.
func (l *Library) Decode(ctx context.Context, video *Video, at float64) (*Decoder, error) {
	f, err := l.open(video.Video)
	if err != nil {
		l.log.Warn("video not opened", "video", video.Video, "error", err)
		return nil, protocol.Errorf(protocol.InvalidRequest, "%s is no longer there", video.Video)
	}
	defer f.Close()
	dec, err := decode(input{openFile, f}, video.Sound, min(at, max(0, video.Seconds-0.2)))
	if err == nil {
		err = dec.ready(ctx, 10*time.Second)
	}
	if err != nil {
		l.log.Warn("video not decoded", "video", video.Video, "error", err)
		return nil, protocol.Errorf(protocol.Unavailable, "%s cannot be played", video.Video)
	}
	return dec, nil
}

// Decoder turns a file into pictures and sound of the fixed format.
type Decoder struct {
	Frames <-chan Frame // closed at the end of the file
	first  chan struct{}
	done   chan struct{}
	cancel context.CancelFunc
	err    error // valid once done is closed
}

func decode(in input, sound bool, at float64) (*Decoder, error) {
	ctx, cancel := context.WithCancel(context.Background())
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "2", "-ss", fmt.Sprintf("%.3f", at)}, in.args...)
	args = append(args, "-map", "0:V:0", "-vf", fmt.Sprintf("scale=%[1]d:%[2]d:force_original_aspect_ratio=decrease:out_color_matrix=bt709:out_range=tv,"+
		"pad=%[1]d:%[2]d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%[3]d:start_time=0,format=yuv420p", Width, Height, Rate), "-f", "rawvideo", "pipe:4")
	n := 1
	if sound {
		n = 2
		args = append(args, "-map", "0:a:0", "-af", fmt.Sprintf("aresample=%d:async=1:first_pts=0", samples), "-ac", "2", "-f", "s16le", "pipe:5")
	}
	readers, writers, err := pipes(n)
	if err != nil {
		cancel()
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr tail
	cmd.Stderr = &stderr
	cmd.ExtraFiles = append([]*os.File{in.file}, writers...)
	err = cmd.Start()
	closeAll(writers)
	if err != nil {
		cancel()
		closeAll(readers)
		return nil, err
	}
	frames := make(chan Frame, 2)
	d := &Decoder{Frames: frames, first: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
	// Files can keep sound and picture about a second apart, and ffmpeg stops
	// reading while either output is full.
	sounds, pictures := make(chan []byte, 10*Rate), make(chan []byte, Rate)
	var reading sync.WaitGroup
	reading.Go(func() {
		defer close(sounds)
		for n == 2 {
			b := make([]byte, soundSize)
			if got, err := io.ReadFull(readers[1], b); got == 0 && err != nil {
				return
			}
			select {
			case sounds <- b:
			case <-ctx.Done():
				return
			}
		}
	})
	reading.Go(func() {
		defer close(pictures)
		for {
			b := make([]byte, pictureSize)
			if _, err := io.ReadFull(readers[0], b); err != nil {
				return
			}
			select {
			case pictures <- b:
			case <-ctx.Done():
				return
			}
		}
	})
	reading.Go(func() {
		defer close(frames)
		silence := make([]byte, soundSize)
		started := false
		for b := range pictures {
			heard, ok := <-sounds
			if !ok {
				heard = silence
			}
			select {
			case frames <- Frame{b, heard}:
			case <-ctx.Done():
				return
			}
			if !started {
				close(d.first)
				started = true
			}
		}
	})
	go func() {
		reading.Wait()
		closeAll(readers)
		err := cmd.Wait()
		cancel()
		if err == nil {
			err = errors.New("no picture")
		}
		d.err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(stderr)))
		close(d.done)
	}()
	return d, nil
}

// ready waits for the first picture.
func (d *Decoder) ready(ctx context.Context, most time.Duration) error {
	select {
	case <-d.first:
		return nil
	case <-d.done:
		select {
		case <-d.first:
			return nil
		default:
			return d.err
		}
	case <-ctx.Done():
		d.Close()
		return ctx.Err()
	case <-time.After(most):
		d.Close()
		return fmt.Errorf("no picture after %s", most)
	}
}

// Close stops the decoder.
func (d *Decoder) Close() { d.cancel() }
