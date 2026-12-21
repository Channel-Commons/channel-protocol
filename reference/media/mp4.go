package media

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

const maxBox = 64 << 20

// Split reads fragmented MP4 and reports the initialization section once and
// then each complete fragment.
func Split(r io.Reader, begin func([]byte), fragment func([]byte)) error {
	in := bufio.NewReaderSize(r, 1<<16)
	var start, current []byte
	begun := false
	for {
		kind, box, err := readBox(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch kind {
		case "ftyp":
			start = box
		case "moov":
			if !begun {
				begin(append(start, box...))
				begun = true
			}
		case "moof":
			current = box
		case "mdat":
			if current != nil && begun {
				fragment(append(current, box...))
			}
			current = nil
		}
	}
}

func readBox(r io.Reader) (string, []byte, error) {
	head := make([]byte, 8, 16)
	if _, err := io.ReadFull(r, head); err != nil {
		return "", nil, err
	}
	size := uint64(binary.BigEndian.Uint32(head))
	kind := string(head[4:8])
	if size == 1 {
		head = head[:16]
		if _, err := io.ReadFull(r, head[8:]); err != nil {
			return "", nil, unexpected(err)
		}
		size = binary.BigEndian.Uint64(head[8:])
	}
	if size < uint64(len(head)) || size > maxBox {
		return "", nil, errors.New("not fragmented MP4, or a box is too large")
	}
	box := make([]byte, size)
	copy(box, head)
	_, err := io.ReadFull(r, box[len(head):])
	return kind, box, unexpected(err)
}

func unexpected(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}
