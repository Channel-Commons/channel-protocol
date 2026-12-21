package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/media"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// output receives one timeline of a stream. A new timeline needs a new output.
type output struct {
	w     io.WriteCloser
	done  chan struct{} // closed when a player exits
	start []byte
	sent  int64
}

func (o *output) close() {
	o.w.Close()
	if o.done != nil {
		<-o.done
	}
}

func player(title string, video bool) (*output, error) {
	args := []string{"-hide_banner", "-loglevel", "error", "-autoexit", "-window_title", title}
	if !video {
		args = append(args, "-nodisp")
	}
	cmd := exec.Command("ffplay", append(args, "-i", "pipe:0")...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start ffplay, which comes with ffmpeg: %w", err)
	}
	o := &output{w: in, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(o.done) }()
	return o, nil
}

var (
	errPlayer = errors.New("the player was closed")
	errClosed = errors.New("cannot continue")
)

// watch plays a media broadcast and joins again after an interruption.
func (a *app) watch(ctx context.Context, args []string) error {
	f := flags("watch")
	parts := f.String("parts", "", "video, audio, or both separated by a comma")
	file := f.String("o", "", "write to this file, or - for standard output, instead of playing")
	limit := f.Duration("for", 0, "stop after this long")
	args, err := need(f, args, 1)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	if err := a.ask(ctx, s, path, protocol.Read); err != nil {
		return err
	}
	if *limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *limit)
		defer cancel()
	}
	var out *output
	defer func() {
		if out != nil {
			out.close()
			fmt.Fprintf(os.Stderr, "Received %d bytes\n", out.sent)
		}
	}()
	timeline, files := "", 0
	// over ends the command when the time given with -for has run out.
	over := func() error {
		if files == 0 && *limit > 0 {
			return fmt.Errorf("nothing arrived from %s within %s", args[0], *limit)
		}
		return nil
	}
	// open makes the output for a new timeline.
	open := func(c protocol.Connection) (err error) {
		name := *file
		switch name {
		case "":
			out, err = player(args[0], c.MediaType != "audio/mp4")
		case "-":
			if files > 0 {
				return fmt.Errorf("%w: the source restarted, which standard output cannot follow", errClosed)
			}
			out = &output{w: os.Stdout}
		default:
			if files > 0 { // keep what was recorded before the source restarted
				extension := filepath.Ext(name)
				name = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, extension), files+1, extension)
			}
			var disk *os.File
			disk, err = os.Create(name)
			out = &output{w: disk}
		}
		if err != nil {
			out = nil
			return fmt.Errorf("%w: %w", errClosed, err)
		}
		files++
		fmt.Fprintf(os.Stderr, "Joined %s directly at %s (%s)\n", args[0], s.Address, strings.Join(c.Parts, " and "))
		return nil
	}
	for wait := time.Second; ; wait = min(2*wait, 15*time.Second) {
		var c protocol.Connection
		began := time.Now()
		err := a.c.Do(ctx, s, "connect", protocol.ConnectRequest{Channel: path, Parts: *parts}, &c)
		if err == nil && c.Transport != "http-fmp4" {
			return fmt.Errorf("%s is sent as %s. Use listen for text", args[0], c.Transport)
		}
		if err == nil {
			joined := ""
			if c.Timeline != nil {
				joined = c.Timeline.ID
			} else {
				fmt.Fprintf(os.Stderr, "%s is offline. Waiting for it to start\n", args[0])
			}
			if out != nil && (joined == "" || joined != timeline) {
				out.close()
				out = nil
			}
			timeline = joined
			err = a.receive(ctx, s, c.URL, func() (*output, error) {
				if out != nil {
					return out, nil
				}
				return out, open(c)
			})
		}
		switch protocol.Code(err) {
		case protocol.AccessDenied, protocol.InvalidRequest, protocol.NotFound:
			return err
		}
		if errors.Is(err, errPlayer) {
			return nil
		}
		if ctx.Err() != nil {
			return over()
		}
		if errors.Is(err, errClosed) {
			return err
		}
		if time.Since(began) > 30*time.Second {
			wait = time.Second
		}
		fmt.Fprintf(os.Stderr, "Interrupted (%v), joining again\n", err)
		select {
		case <-ctx.Done():
			return over()
		case <-time.After(wait):
		}
	}
}

// receive copies whole fragments, so an interruption never leaves half of one.
// A player gets two fragments at first, to have some in reserve.
func (a *app) receive(ctx context.Context, s *protocol.Service, url string, open func() (*output, error)) error {
	res, err := a.c.Open(ctx, s, url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body := bufio.NewReader(res.Body)
	if _, err := body.Peek(1); err != nil { // an offline channel sends nothing until it is live
		return err
	}
	out, err := open()
	if err != nil {
		return err
	}
	if out.done != nil {
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			select {
			case <-out.done:
				res.Body.Close()
			case <-stop:
			}
		}()
	}
	var failed error
	write := func(p []byte) {
		if failed == nil {
			var n int
			n, failed = out.w.Write(p)
			out.sent += int64(n)
		}
		if failed != nil {
			res.Body.Close()
		}
	}
	var held []byte
	fragments := 0
	err = media.Split(body, func(start []byte) {
		if out.start == nil {
			out.start = start
			held = start
		} else if !bytes.Equal(out.start, start) {
			failed = errors.New("the stream changed format")
			res.Body.Close()
		}
	}, func(fragment []byte) {
		fragments++
		if fragments == 1 && out.done != nil {
			held = append(held, fragment...)
			return
		}
		write(append(held, fragment...))
		held = nil
	})
	if out.done != nil {
		select {
		case <-out.done:
			return errPlayer
		default:
		}
		if failed != nil {
			return errPlayer
		}
	}
	if err == nil {
		err = errors.New("the stream ended")
	}
	return errors.Join(failed, err)
}
