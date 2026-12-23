package dialog

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
)

func TestMkdirPrefillName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		entry localfs.Entry
		want  string
	}{
		{
			name:  "file strips last extension",
			entry: localfs.Entry{Name: "cursor-name.txt", Type: localfs.EntryFile},
			want:  "cursor-name",
		},
		{
			name:  "compound extension keeps inner suffix",
			entry: localfs.Entry{Name: "archive.tar.gz", Type: localfs.EntryFile},
			want:  "archive.tar",
		},
		{
			name:  "dot followed by a space is not an extension",
			entry: localfs.Entry{Name: "01. river stone", Type: localfs.EntryFile},
			want:  "01. river stone",
		},
		{
			name:  "file without extension unchanged",
			entry: localfs.Entry{Name: "README", Type: localfs.EntryFile},
			want:  "README",
		},
		{
			name:  "dotfile with no stem unchanged",
			entry: localfs.Entry{Name: ".gitignore", Type: localfs.EntryFile},
			want:  ".gitignore",
		},
		{
			name:  "directory keeps dotted name",
			entry: localfs.Entry{Name: "photos.backup", Type: localfs.EntryDirectory},
			want:  "photos.backup",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mkdirPrefillName(tt.entry); got != tt.want {
				t.Fatalf("mkdirPrefillName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCommonNameStem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		typ  localfs.EntryType
		want string
	}{
		{"river-stone.mkv", localfs.EntryFile, "river-stone"},
		{"river-stone.torrent", localfs.EntryFile, "river-stone"},
		{"river-stone.tar.gz", localfs.EntryFile, "river-stone"},
		{"river-stone.7z.001", localfs.EntryFile, "river-stone"},
		{"river.stone", localfs.EntryDirectory, "river.stone"},
	}
	for _, tt := range tests {
		if got := commonNameStem(localfs.Entry{Name: tt.name, Type: tt.typ}); got != tt.want {
			t.Errorf("commonNameStem(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
