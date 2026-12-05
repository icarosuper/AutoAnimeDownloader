package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The real case is the truncated one: the daemon rewrote it with the defaults, moved to another
// library folder and orphaned the episodes of the real one.
func TestLoadConfigs_RefusesAnUnreadableFileAndLeavesItAlone(t *testing.T) {
	for name, content := range map[string]string{
		"empty":      "",
		"whitespace": " \n",
		"null":       "null",
		"wrong type": `{"check_interval": "10"}`,
		"truncated":  `{"completed_anime_path": "/mnt/hdd/An`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
			m := NewManager(NewOSFileSystem(), path, filepath.Join(dir, "e"), filepath.Join(dir, "b"), filepath.Join(dir, "s"), filepath.Join(dir, "sa"))

			if cfg, err := m.LoadConfigs(); !errors.Is(err, ErrConfigUnreadable) || cfg != nil {
				t.Errorf("LoadConfigs() = %v, %v, want nil and ErrConfigUnreadable", cfg, err)
			}
			if got, _ := os.ReadFile(path); string(got) != content {
				t.Errorf("config.json was rewritten: %q", got)
			}
		})
	}
}

func TestWriteFileSync_ReplacesTheWholeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	for _, content := range []string{"a longer content", "short"} {
		if err := NewOSFileSystem().WriteFileSync(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Errorf("content = %q, want %q", got, content)
		}
	}
}
