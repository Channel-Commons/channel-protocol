package testbed

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/Channel-Commons/channel-protocol/reference/listen"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

// Memory is a store that several copies of a program can share.
type Memory struct {
	mu      sync.Mutex
	raw     []byte
	version int
	long    map[string][]byte
}

func (m *Memory) Version() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strconv.Itoa(m.version), nil
}

func (m *Memory) Load() ([]byte, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.raw, strconv.Itoa(m.version), nil
}

func (m *Memory) Save(raw []byte, was string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if was != strconv.Itoa(m.version) {
		return "", store.ErrChanged
	}
	m.raw, m.version = raw, m.version+1
	return strconv.Itoa(m.version), nil
}

func (m *Memory) Put(name string, raw []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.long == nil {
		m.long = map[string][]byte{}
	}
	m.long[name] = raw
	return nil
}

func (m *Memory) Get(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if raw, ok := m.long[name]; ok {
		return raw, nil
	}
	return nil, errors.New("nothing is kept under this name")
}

func (m *Memory) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.long, name)
	return nil
}

// Memories returns a Config.Store that keeps everything in memory.
func Memories() func(string) store.Store {
	var mu sync.Mutex
	all := map[string]*Memory{}
	return func(name string) store.Store {
		mu.Lock()
		defer mu.Unlock()
		if all[name] == nil {
			all[name] = &Memory{}
		}
		return all[name]
	}
}

// Files returns a Config.Store with a file for each program.
func Files(dir string) func(string) store.Store {
	return func(name string) store.Store { return store.File(filepath.Join(dir, name+".json")) }
}

// Loopback is a Config.Open that gives each server its own port on this
// machine.
func Loopback(h http.Handler) (string, func(), error) {
	server := httptest.NewUnstartedServer(h)
	server.Listener = listen.FullClose(server.Listener)
	server.Start()
	return server.URL, func() { server.CloseClientConnections(); server.Close() }, nil
}
