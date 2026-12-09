package variables

import (
	"bytes"
	"io"
	"strings"
)

// Redactor masks literal credentials across writes before output reaches durable storage.
type Redactor struct {
	out      io.Writer
	patterns [256][][]byte
	pending  []byte
	covered  int
	matched  bool
}

// NewRedactor includes sizeable individual lines of multiline credentials because
// shell tools can print those lines separately.
func NewRedactor(out io.Writer, values []string) *Redactor {
	r := &Redactor{out: out}
	seen := map[string]bool{}
	add := func(value string) {
		if value != "" && !seen[value] {
			r.patterns[value[0]] = append(r.patterns[value[0]], []byte(value))
			seen[value] = true
		}
	}
	for _, value := range values {
		add(value)
		for _, line := range strings.Split(value, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if len(line) >= 8 {
				add(line)
			}
		}
	}
	return r
}

func (r *Redactor) Write(data []byte) (int, error) {
	r.pending = append(r.pending, data...)
	if err := r.drain(false); err != nil {
		return 0, err
	}
	return len(data), nil
}

// Flush releases a final partial match only after the input stream has ended.
func (r *Redactor) Flush() error {
	return r.drain(true)
}

// ContainsSecret detects credentials in a stream without buffering the whole stream.
func ContainsSecret(source io.Reader, values []string) (bool, error) {
	if len(values) == 0 {
		return false, nil
	}
	r := NewRedactor(io.Discard, values)
	if _, err := io.Copy(r, source); err != nil {
		return false, err
	}
	err := r.Flush()
	return r.matched, err
}

func (r *Redactor) drain(final bool) error {
	var clear []byte
	i := 0
scan:
	for i < len(r.pending) {
		tail := r.pending[i:]
		longest := 0
		for _, pattern := range r.patterns[tail[0]] {
			if len(tail) < len(pattern) {
				if !final && bytes.HasPrefix(pattern, tail) {
					break scan
				}
			} else if len(pattern) > longest && bytes.HasPrefix(tail, pattern) {
				longest = len(pattern)
			}
		}
		if r.covered == 0 && longest > 0 {
			r.matched = true
			clear = append(clear, "***"...)
		}
		r.covered = max(r.covered, longest)
		if r.covered > 0 {
			r.covered--
		} else {
			clear = append(clear, tail[0])
		}
		i++
	}
	r.pending = r.pending[:copy(r.pending, r.pending[i:])]
	if len(clear) == 0 {
		return nil
	}
	_, err := r.out.Write(clear)
	return err
}
