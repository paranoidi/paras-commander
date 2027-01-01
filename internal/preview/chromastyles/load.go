package chromastyles

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/styles"
)

// mu guards custom/loadWarnings: multiple App instances (e.g. in tests) can load
// config and render previews concurrently, both touching this process-wide registry.
var mu sync.RWMutex

var (
	custom       = map[string]*chroma.Style{}
	loadWarnings []error
)

// LoadWarnings returns non-fatal issues from the most recent LoadFromDir call.
func LoadWarnings() []error {
	mu.RLock()
	defer mu.RUnlock()
	return loadWarnings
}

// ResetForTest clears custom styles and load warnings between tests.
func ResetForTest() {
	mu.Lock()
	defer mu.Unlock()
	custom = map[string]*chroma.Style{}
	loadWarnings = nil
}

// LoadFromDir loads Chroma XML styles from dir into the custom registry.
// The custom map is replaced on each call. Invalid sibling .xml files are skipped
// and recorded in LoadWarnings; a missing directory is not an error.
func LoadFromDir(dir string) error {
	mu.Lock()
	defer mu.Unlock()
	custom = map[string]*chroma.Style{}
	loadWarnings = nil

	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read preview styles dir %q: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".xml" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := loadFile(path); err != nil {
			loadWarnings = append(loadWarnings, err)
		}
	}
	if len(loadWarnings) > 0 {
		return fmt.Errorf("load preview styles from %q: %w", dir, errors.Join(loadWarnings...))
	}
	return nil
}

func loadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	style, err := chroma.NewXMLStyle(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	name := strings.ToLower(strings.TrimSpace(style.Name))
	if name == "" {
		return fmt.Errorf("%s: style name is required", filepath.Base(path))
	}
	if name == "default" {
		return fmt.Errorf("%s: style name %q is reserved", filepath.Base(path), style.Name)
	}
	if _, exists := custom[name]; exists {
		return fmt.Errorf("%s: duplicate preview style name %q", filepath.Base(path), style.Name)
	}
	custom[name] = style
	return nil
}

// lookup resolves name to its lowercase key and its custom or built-in Chroma style.
func lookup(name string) (key string, style *chroma.Style, ok bool) {
	key = strings.ToLower(strings.TrimSpace(name))
	mu.RLock()
	style, ok = custom[key]
	mu.RUnlock()
	if !ok {
		style, ok = styles.Lookup(key)
	}
	return key, style, ok
}

// Get returns a custom preview style or a built-in Chroma style, or the fallback style.
func Get(name string) *chroma.Style {
	if _, style, ok := lookup(name); ok {
		return style
	}
	return styles.Fallback
}

// CanonicalName returns the lowercase registry key for a valid style name, or "" when name is
// neither a custom nor a built-in style.
func CanonicalName(name string) string {
	if key, _, ok := lookup(name); ok {
		return key
	}
	return ""
}
