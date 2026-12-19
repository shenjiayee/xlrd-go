package xlrd

import (
	"fmt"
	"io"
)

// HexDump 按 xlrd 的约定将 NUL 显示为 ~，其他非打印字节显示为 ?。
func HexDump(w io.Writer, data []byte) error { return hexDump(w, data, 0) }
func hexDump(w io.Writer, data []byte, base int) error {
	for offset := 0; offset < len(data); offset += 16 {
		piece := data[offset:min(len(data), offset+16)]
		var chars [16]byte
		for i, c := range piece {
			switch {
			case c == 0:
				chars[i] = '~'
			case c < 32 || c > 126:
				chars[i] = '?'
			default:
				chars[i] = c
			}
		}
		if _, err := fmt.Fprintf(w, "%5d:      %-48s %s\n", base+offset, fmt.Sprintf("% x", piece), chars[:len(piece)]); err != nil {
			return err
		}
	}
	return nil
}

// CountRecords 按 BIFF 记录名统计数量，跳过流末尾的零填充。
func CountRecords(data []byte) (map[string]int, error) {
	counts := make(map[string]int)
	err := walkRecords(data, func(_ int, _ uint16, name string, _ []byte) error {
		counts[name]++
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// Dump 输出工作簿记录及其原始内容，可能包含工作簿内的敏感数据。
func Dump(w io.Writer, data []byte) error {
	return walkRecords(data, func(offset int, id uint16, name string, body []byte) error {
		if _, err := fmt.Fprintf(w, "%5d: %04x %s (%d bytes)\n", offset, id, name, len(body)); err != nil {
			return err
		}
		return hexDump(w, body, offset+4)
	})
}

func walkRecords(data []byte, visit func(int, uint16, string, []byte) error) error {
	if len(data) < 2 || data[0] != 9 {
		var err error
		data, err = workbookStream(data)
		if err != nil {
			return err
		}
	}
	r := records(data)
	last := len(data)
	for last > 0 && data[last-1] == 0 {
		last--
	}
	for len(r) > 0 {
		pos := len(data) - len(r)
		if pos >= last {
			break
		}
		id, d, err := r.next()
		if err != nil {
			return fmt.Errorf("BIFF offset %d: %w", pos, err)
		}
		name := recordNames[id]
		if id == 0 && len(d) == 0 {
			name = "<Dummy (zero)>"
		} else if name == "" {
			name = fmt.Sprintf("Unknown_0x%04X", id)
		}
		if err := visit(pos, id, name, d); err != nil {
			return err
		}
	}
	return nil
}
