package config

import (
	"fmt"
	"math"
	"strings"

	"github.com/dustin/go-humanize"
)

// ByteSize is a size in bytes written in config.toml as a human string such as "8GiB",
// "512 MiB" or a bare byte count.
type ByteSize int64

var byteSizeUnits = [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

// UnmarshalText parses a human size (go-humanize ParseBytes); negative or overflowing values fail.
// A bare one-letter unit ("8G", "512m") is binary, as in du and ls: "8G" is "8GiB".
func (b *ByteSize) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	if len(s) > 1 && strings.ContainsRune("kKmMgGtTpPeE", rune(s[len(s)-1])) {
		s += "iB"
	}
	n, err := humanize.ParseBytes(s)
	if err != nil {
		return fmt.Errorf("invalid size %q (want e.g. \"8GiB\", \"512MiB\" or a byte count): %w", text, err)
	}
	if n > math.MaxInt64 {
		return fmt.Errorf("invalid size %q: too large", text)
	}
	*b = ByteSize(n)
	return nil
}

// MarshalText writes the largest binary unit that represents b exactly ("8GiB", "1536MiB", "1000B").
func (b ByteSize) MarshalText() ([]byte, error) {
	n, unit := int64(b), 0
	for n != 0 && n%1024 == 0 && unit < len(byteSizeUnits)-1 {
		n /= 1024
		unit++
	}
	return fmt.Appendf(nil, "%d%s", n, byteSizeUnits[unit]), nil
}
