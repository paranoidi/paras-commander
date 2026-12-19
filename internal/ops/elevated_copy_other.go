//go:build !unix

package ops

import "context"

// elevatedStreamCopy has no sudo to run dd with here: the plain copy's error stands.
func elevatedStreamCopy(_ context.Context, _, _ string, _ Options, _ []byte, _ func(int64), cause error) error {
	return cause
}
