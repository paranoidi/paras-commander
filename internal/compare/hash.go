package compare

import (
	"context"
	"crypto/sha256"
	"io"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fsbackend"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// HashFile reads loc and returns SHA-256 of its contents. onRead, when set, receives the
// cumulative bytes read after each block.
func HashFile(ctx context.Context, loc pathloc.Path, buf []byte, onRead func(read int64)) ([32]byte, error) {
	be, err := fsbackend.Default().Backend(loc)
	if err != nil {
		return [32]byte{}, err
	}
	rc, err := be.OpenRead(ctx, loc)
	if err != nil {
		return [32]byte{}, err
	}
	defer func() { _ = rc.Close() }()

	h := sha256.New()
	if len(buf) == 0 {
		buf = make([]byte, config.DefaultCompareReadBufferKiB*1024)
	}
	var total int64
	for {
		if ctx.Err() != nil {
			return [32]byte{}, ctx.Err()
		}
		n, readErr := rc.Read(buf)
		if n > 0 {
			if _, werr := h.Write(buf[:n]); werr != nil {
				return [32]byte{}, werr
			}
			total += int64(n)
			if onRead != nil {
				onRead(total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return [32]byte{}, readErr
		}
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
