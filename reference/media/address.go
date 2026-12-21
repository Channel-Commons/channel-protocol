package media

import (
	"context"
	"errors"
	"time"
)

// at makes ffmpeg read an http or https address. Only formats that hold their
// own pictures and sound are allowed, because a list, such as HLS, could make
// ffmpeg open other addresses.
func at(address string) input {
	return input{args: []string{"-protocol_whitelist", "http,https,tls,tcp",
		"-format_whitelist", "mov,mp4,matroska,webm,avi,mpeg,mpegts,ogg", "-i", address}}
}

// Examine reads what a video at an address contains. Only use addresses that
// you chose: whoever answers there can send this machine to another one.
func Examine(ctx context.Context, address string) (*Video, error) {
	return examine(ctx, address, at(address))
}

// Decode starts a video at an address and waits for its first picture. Video
// comes from Examine. ctx limits only the wait.
func Decode(ctx context.Context, video *Video, seconds float64) (*Decoder, error) {
	dec, err := decode(at(video.Video), video.Sound, min(seconds, max(0, video.Seconds-0.2)))
	if err == nil {
		err = dec.ready(ctx, time.Minute)
	}
	if err != nil {
		return nil, errors.Join(errors.New("the video cannot be played"), err)
	}
	return dec, nil
}
