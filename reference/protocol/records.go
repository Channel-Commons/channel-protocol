package protocol

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Broadcast = "broadcast"
	Queue     = "queue"

	AudioVideo = "audiovideo"
	Video      = "video"
	Audio      = "audio"
	Text       = "text"

	Remove = "remove"
	Retain = "retain"

	ByKey        = "key" // ways to recognise people
	ByConnection = "connection"
	ByOAuth      = "oauth"

	Live    = "live"
	Offline = "offline"

	Resume    = "resume" // where a channel starts when it wakes
	SkipAhead = "skip_ahead"
	Restart   = "restart"

	Read  = "read"
	Write = "write"
)

type Identity struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
}

type Channel struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Address     string `json:"address,omitempty"`
	Delivery    string `json:"delivery"`
	Stream      string `json:"stream"`
	QueueMode   string `json:"queue_mode,omitempty"`
	OnWake      string `json:"on_wake,omitempty"`
}

type Service struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Address     string    `json:"address"`
	URL         string    `json:"url"`
	Owner       string    `json:"owner,omitempty"`
	Channels    []Channel `json:"channels"`
	Status      string    `json:"status,omitempty"`
}

type Grant struct {
	Identity  string     `json:"identity"`
	Channel   string     `json:"channel"`
	Right     string     `json:"right"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// Item is a queue or broadcast item. Pulling fills Content, URL and StreamURL.
type Item struct {
	ID        string    `json:"id"`
	Sequence  int64     `json:"sequence"`
	Writer    string    `json:"writer"`
	MediaType string    `json:"media_type"`
	Size      int       `json:"size"`
	WrittenAt time.Time `json:"written_at"`
	State     string    `json:"state,omitempty"`
	Content   string    `json:"content,omitempty"`
	URL       string    `json:"url,omitempty"`
	StreamURL string    `json:"stream_url,omitempty"`
	Timeline  string    `json:"timeline,omitempty"`
	MediaTime *float64  `json:"media_time,omitempty"`
}

type Timeline struct {
	ID    string    `json:"id"`
	Epoch time.Time `json:"epoch"`
}

// Message is the content of an item written to the network's channel.
type Message struct {
	Type string      `json:"type"`
	Body MessageBody `json:"body"`
}

type MessageBody struct {
	ID          string    `json:"id,omitempty"`
	DisplayName string    `json:"display_name,omitempty"`
	Name        string    `json:"name,omitempty"`
	Description string    `json:"description,omitempty"`
	Channels    []Channel `json:"channels,omitempty"`
	Consent     string    `json:"consent,omitempty"`
	URL         string    `json:"url,omitempty"`
}

// Reply is the content of the network's answer to a Message.
type Reply struct {
	InReplyTo string    `json:"in_reply_to"`
	OK        bool      `json:"ok"`
	Identity  *Identity `json:"identity,omitempty"`
	Service   *Service  `json:"service,omitempty"`
	Error     *Error    `json:"error,omitempty"`
}

var (
	nameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	pathRE = regexp.MustCompile(`^(/[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

// CheckName validates an identity id or a service name.
func CheckName(what, name string) error {
	if !nameRE.MatchString(name) {
		return Errorf(InvalidRequest, "%s must be 1 to 63 lowercase letters, digits or inner hyphens", what)
	}
	return nil
}

// CheckText validates a free text field.
func CheckText(what, s string, limit int, required bool) error {
	if required && strings.TrimSpace(s) == "" {
		return Errorf(InvalidRequest, "%s is required", what)
	}
	if utf8.RuneCountInString(s) > limit {
		return Errorf(InvalidRequest, "%s is longer than %d characters", what, limit)
	}
	return nil
}

// CheckChannels validates the channels an owner supplies.
func CheckChannels(channels []Channel) error {
	if len(channels) == 0 {
		return Errorf(InvalidRequest, "a service needs at least one channel")
	}
	seen := map[string]bool{}
	for _, c := range channels {
		if err := CheckText("channel name", c.Name, 100, true); err != nil {
			return err
		}
		if err := CheckText("channel description", c.Description, 500, true); err != nil {
			return err
		}
		if !pathRE.MatchString(c.Path) || len(c.Path) > 200 {
			return Errorf(InvalidRequest, "channel path %q is not valid", c.Path)
		}
		switch strings.Split(c.Path, "/")[1] {
		case "v1", "mcp":
			return Errorf(InvalidRequest, "channel path %s is reserved", c.Path)
		}
		if seen[c.Path] {
			return Errorf(InvalidRequest, "channel path %s appears twice", c.Path)
		}
		seen[c.Path] = true
		switch c.Stream {
		case AudioVideo, Video, Audio, Text:
		default:
			return Errorf(InvalidRequest, "unknown stream type %q", c.Stream)
		}
		switch {
		case c.Delivery == Queue && (c.QueueMode == Remove || c.QueueMode == Retain):
		case c.Delivery == Queue:
			return Errorf(InvalidRequest, "queue %s needs queue_mode remove or retain", c.Path)
		case c.Delivery == Broadcast && c.QueueMode == "":
		case c.Delivery == Broadcast:
			return Errorf(InvalidRequest, "broadcast %s cannot have a queue_mode", c.Path)
		default:
			return Errorf(InvalidRequest, "unknown delivery type %q", c.Delivery)
		}
		switch {
		case c.OnWake == "":
		case c.Delivery == Queue:
			return Errorf(InvalidRequest, "queue %s cannot have on_wake", c.Path)
		case c.OnWake != Resume && c.OnWake != SkipAhead && c.OnWake != Restart:
			return Errorf(InvalidRequest, "on_wake of %s must be resume, skip_ahead or restart", c.Path)
		}
	}
	return nil
}

// Parts lists what a stream type carries.
func Parts(stream string) []string {
	switch stream {
	case AudioVideo:
		return []string{Video, Audio}
	case Video, Audio:
		return []string{stream}
	}
	return nil
}
