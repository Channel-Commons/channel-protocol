// Package store keeps the state of one program: a value that is read whole,
// changed, and saved whole.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ErrChanged means that another copy of the program saved first. The change
// was dropped, and the same request can be tried again.
var ErrChanged = errors.New("another copy of this program changed the state first")

// Store holds the saved form of one value.
type Store interface {
	// Load returns what was last saved, as JSON, and its version. Without
	// anything saved it returns nil.
	Load() (raw []byte, version string, err error)
	// Version returns the version of what was last saved. A store that only
	// one program can use always returns "".
	Version() (string, error)
	// Save replaces the given version, or returns ErrChanged.
	Save(raw []byte, was string) (version string, err error)
}

// File is a store in one file, replaced atomically. One program uses it.
type File string

func (f File) Version() (string, error) { return "", nil }

func (f File) Load() ([]byte, string, error) {
	raw, err := os.ReadFile(string(f))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", nil
	}
	return raw, "", err
}

// Save writes so that a crash leaves either the old or the new file.
func (f File) Save(raw []byte, _ string) (string, error) {
	path := string(f)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	t, err := os.CreateTemp(filepath.Dir(path), ".state-*") // created with mode 0600
	if err != nil {
		return "", err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(raw)
	if err == nil {
		err = t.Sync()
	}
	if closeErr := t.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return "", os.Rename(t.Name(), path)
}

// Load reads a file into v. A missing file leaves v unchanged.
func Load(path string, v any) error {
	raw, _, err := File(path).Load()
	if err != nil || raw == nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// Save writes v to a file.
func Save(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", " ")
	if err == nil {
		_, err = File(path).Save(raw, "")
	}
	return err
}

// Kept is a value in memory and the store that holds it. When a change cannot
// be saved, the value goes back to what was saved. Its owner holds a lock
// around every use.
type Kept[T any] struct {
	Value T
	// Changed is called after the value was replaced with one that another
	// copy of the program saved.
	Changed func()

	store   Store
	empty   func() T
	version string
	current time.Time // when Value was last known to be what is saved
	lost    bool      // Value may differ from what is saved
}

// Keep loads a value, or starts with an empty one.
func Keep[T any](s Store, empty func() T) (*Kept[T], error) {
	k := &Kept[T]{store: s, empty: empty}
	return k, k.load()
}

func (k *Kept[T]) load() error {
	k.lost = true
	now := time.Now()
	raw, version, err := k.store.Load()
	if err != nil {
		return err
	}
	v := k.empty()
	if raw != nil {
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("saved state is damaged: %w", err)
		}
	}
	k.Value, k.version, k.current, k.lost = v, version, now, false
	return nil
}

// Refresh takes over what another copy has saved.
func (k *Kept[T]) Refresh() error {
	if !k.lost {
		now := time.Now()
		version, err := k.store.Version()
		if err != nil {
			return err
		}
		if version == k.version {
			k.current = now
			return nil
		}
	}
	if err := k.load(); err != nil {
		return err
	}
	if k.Changed != nil {
		k.Changed()
	}
	return nil
}

// Save saves the value. After an error the value is what was saved before.
func (k *Kept[T]) Save() error {
	if k.lost {
		return errors.Join(errors.New("the saved state is not known"), k.Refresh())
	}
	raw, err := json.MarshalIndent(k.Value, "", " ")
	if err != nil {
		return errors.Join(err, k.load())
	}
	now := time.Now()
	version, err := k.store.Save(raw, k.version)
	if err != nil {
		k.lost = true
		if again := k.Refresh(); again != nil && !errors.Is(err, ErrChanged) {
			err = errors.Join(err, again)
		}
		return err
	}
	k.version, k.current = version, now
	return nil
}

// Shared reports whether other copies of the program can use the same state.
func (k *Kept[T]) Shared() bool { return k.version != "" }

// Age is how long ago the value was known to be what is saved. For a store
// that only one program uses it is 0.
func (k *Kept[T]) Age() time.Duration {
	if !k.Shared() && !k.lost {
		return 0
	}
	return time.Since(k.current)
}

// Again repeats a change for as long as other copies are first.
func Again(change func() error) error {
	for wait := 5 * time.Millisecond; ; wait *= 2 {
		err := change()
		if !errors.Is(err, ErrChanged) || wait > time.Second {
			return err
		}
		time.Sleep(wait)
	}
}
