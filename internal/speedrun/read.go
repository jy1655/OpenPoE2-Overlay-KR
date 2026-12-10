package speedrun

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"time"
)

const tailLimit = 8 << 20

// Read resumes at the saved offset within the last 8 MiB.
func (b *Book) Read(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	size := info.Size()
	if b.Pos.Path != path || b.Pos.Offset > size || size-b.Pos.Offset > tailLimit {
		if !b.Pos.Last.IsZero() {
			b.Skip = b.Pos.Last
		}
		start := max(0, size-tailLimit)
		if start > 0 {
			r := bufio.NewReader(io.NewSectionReader(f, start, size-start))
			for {
				part, err := r.ReadSlice('\n')
				start += int64(len(part))
				if err != bufio.ErrBufferFull {
					break
				}
			}
		}
		b.Pos = Pos{Path: path, Offset: start, Last: b.Pos.Last}
		b.Slice = Slice{}
		if err := b.readOthers(f, size); err != nil {
			return false, err
		}
	}
	if b.Pos.Offset == size {
		return false, nil
	}
	r := bufio.NewReaderSize(io.NewSectionReader(f, b.Pos.Offset, size-b.Pos.Offset), 256<<10)
	// The time of the line before, read only when a line needs it (the
	// game's start ends the time of its last line).
	var prevRaw [19]byte
	havePrev := false
	prevTime := func() time.Time {
		if havePrev {
			if t, ok := logTime(string(prevRaw[:])); ok {
				return t
			}
		}
		return b.Pos.Last
	}
	read := false
	for {
		raw, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			// A very long line (no line read here is): skip it whole.
			n := int64(len(raw))
			for err == bufio.ErrBufferFull {
				raw, err = r.ReadSlice('\n')
				n += int64(len(raw))
			}
			if err != nil {
				break
			}
			b.Pos.Offset += n
			continue
		}
		if err != nil {
			break // the rest is not a whole line yet: read next time
		}
		b.Pos.Offset += int64(len(raw))
		read = true
		if quick(raw) {
			if l, ok := parseLine(string(bytes.TrimRight(raw, "\r\n"))); ok {
				b.feed(l, prevTime())
			}
		}
		if len(raw) >= 19 && raw[0] >= '0' && raw[0] <= '9' {
			copy(prevRaw[:], raw[:19])
			havePrev = true
		}
	}
	if t := prevTime(); t.After(b.Pos.Last) {
		b.Pos.Last = t
	}
	if !b.Skip.IsZero() && b.Pos.Last.After(b.Skip) {
		b.Skip = time.Time{}
	}
	return read, nil
}

// readOthers takes the names of the other players from the retained log tail, so
// that a level of a party member is not taken for the player's even before
// the log shows them joining.
func (b *Book) readOthers(f *os.File, size int64) error {
	r := bufio.NewReaderSize(io.NewSectionReader(f, b.Pos.Offset, size-b.Pos.Offset), 256<<10)
	mark := []byte(" the area.")
	for {
		raw, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if bytes.Contains(raw, mark) || bytes.Contains(raw, []byte("님이 지역")) {
			if l, ok := parseLine(string(bytes.TrimRight(raw, "\r\n"))); ok && l.kind == lineOther {
				b.addOther(l.name)
			}
		}
	}
}
