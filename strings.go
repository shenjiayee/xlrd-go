package xlrd

import (
	"io"
	"unicode/utf16"
)

// Continuations have an encoding flag only when character data resumes.
type stringReader struct {
	data []byte
	more [][]byte
}

func (r *stringReader) advance() error {
	if len(r.more) == 0 {
		return io.ErrUnexpectedEOF
	}
	r.data, r.more = r.more[0], r.more[1:]
	return nil
}

func (r *stringReader) take(n int) ([]byte, error) {
	for len(r.data) == 0 {
		if err := r.advance(); err != nil {
			return nil, err
		}
	}
	if n > len(r.data) {
		return nil, io.ErrUnexpectedEOF
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b, nil
}

func (r *stringReader) characters(n int, flag byte) (string, error) {
	units := make([]uint16, 0, n)
	for len(units) < n {
		if len(r.data) == 0 {
			if err := r.advance(); err != nil || len(r.data) < 2 {
				return "", io.ErrUnexpectedEOF
			}
			flag, r.data = r.data[0], r.data[1:]
		}
		if flag&1 == 0 {
			units = append(units, uint16(r.data[0]))
			r.data = r.data[1:]
		} else {
			if len(r.data) < 2 {
				return "", io.ErrUnexpectedEOF
			}
			units = append(units, le.Uint16(r.data))
			r.data = r.data[2:]
		}
	}
	return string(utf16.Decode(units)), nil
}

func (r *records) continuations() ([][]byte, error) {
	var parts [][]byte
	for len(*r) >= 2 && le.Uint16(*r) == 0x3c {
		_, part, err := r.next()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func (r *records) unicodeString(data []byte) (string, error) {
	more, err := r.continuations()
	if err != nil {
		return "", err
	}
	reader := stringReader{data, more}
	return reader.readString()
}

func sharedStrings(data []byte, more [][]byte) ([]string, error) {
	return parseStrings(data, more, nil)
}

func parseStrings(data []byte, more [][]byte, rich map[uint32][]RichTextRun) ([]string, error) {
	if len(data) < 8 {
		return nil, io.ErrUnexpectedEOF
	}
	r := stringReader{data[8:], more}
	var result []string
	for i := range le.Uint32(data[4:]) {
		var runs []RichTextRun
		str, err := r.readRich(&runs)
		if err != nil {
			return nil, err
		}
		result = append(result, str)
		if len(runs) > 0 && rich != nil {
			rich[i] = runs
		}
	}
	return result, nil
}

func (r *stringReader) readString() (string, error) {
	return r.readRich(nil)
}

func (r *stringReader) readRich(output *[]RichTextRun) (string, error) {
	header, err := r.take(3)
	if err != nil {
		return "", err
	}
	flags := header[2]
	var skip uint64
	var count uint16
	if flags&8 != 0 {
		runs, err := r.take(2)
		if err != nil {
			return "", err
		}
		count = le.Uint16(runs)
	}
	if flags&4 != 0 {
		ext, err := r.take(4)
		if err != nil {
			return "", err
		}
		skip += uint64(le.Uint32(ext))
	}
	str, err := r.characters(int(le.Uint16(header)), flags)
	if err != nil {
		return "", err
	}
	if output != nil {
		for range count {
			var buf [4]byte
			if err := r.readBytes(buf[:]); err != nil {
				return "", err
			}
			*output = append(*output, RichTextRun{int(le.Uint16(buf[:])), int(le.Uint16(buf[2:]))})
		}
	} else {
		skip += 4 * uint64(count)
	}
	for skip > 0 {
		if len(r.data) == 0 {
			if err := r.advance(); err != nil {
				return "", err
			}
		}
		n := min(skip, uint64(len(r.data)))
		r.data = r.data[n:]
		skip -= n
	}
	return str, nil
}
