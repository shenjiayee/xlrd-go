package xlrd

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

const endChain = 0xfffffffe

func words(data []byte) []uint32 {
	out := make([]uint32, len(data)/4)
	for i := range out {
		out[i] = le.Uint32(data[i*4:])
	}
	return out
}

type sectors struct {
	data []byte
	size int
	fat  []uint32
	used []bool
}

func (s sectors) get(id uint32) ([]byte, error) {
	if uint64(id) >= uint64(len(s.data)/s.size) {
		return nil, fmt.Errorf("OLE sector %d out of bounds", id)
	}
	pos := int(id) * s.size
	return s.data[pos : pos+s.size], nil
}

// A directory has no declared byte length in version 3. For other streams
// verify the allocation chain before trimming the final sector's padding.
func (s sectors) read(id uint32, size uint64, directory bool) ([]byte, error) {
	seen := s.used
	if seen == nil {
		seen = make([]bool, len(s.data)/s.size)
	}
	var data []byte
	start := id
	contiguous := true
	for id != endChain {
		if uint64(id) >= uint64(len(seen)) || seen[id] || uint64(id) >= uint64(len(s.fat)) {
			return nil, fmt.Errorf("invalid or cyclic OLE chain at %d", id)
		}
		seen[id] = true
		block, err := s.get(id)
		if err != nil {
			return nil, err
		}
		if !directory && uint64(len(data)) >= size {
			return nil, fmt.Errorf("OLE chain exceeds stream size")
		}
		// Borrow contiguous sectors until the first discontinuity. Never
		// append into the caller's backing array.
		if contiguous && int(id) == int(start)+len(data)/s.size {
			end := (int(id) + 1) * s.size
			data = s.data[int(start)*s.size : end : end]
		} else {
			contiguous = false
			data = append(data, block...)
		}
		id = s.fat[id]
	}
	if directory {
		return data, nil
	}
	if size > uint64(len(data)) {
		return nil, fmt.Errorf("truncated OLE stream")
	}
	return data[:size], nil
}

func workbookStream(data []byte) ([]byte, error) {
	return readWorkbookStream(data, false)
}

func readWorkbookStream(data []byte, allowOverlap bool) ([]byte, error) {
	if len(data) < 512 || !bytes.Equal(data[:8], []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		return nil, fmt.Errorf("%w: expected XLS OLE header", ErrUnsupportedFormat)
	}
	version, shift := le.Uint16(data[26:]), le.Uint16(data[30:])
	if !(version == 3 && shift == 9 || version == 4 && shift == 12) || le.Uint16(data[28:]) != 0xfffe || le.Uint16(data[32:]) != 6 || le.Uint32(data[56:]) != 4096 {
		return nil, fmt.Errorf("unsupported OLE header")
	}
	size := 1 << shift
	if len(data) < size {
		return nil, fmt.Errorf("truncated OLE header")
	}
	s := sectors{data: data[size:], size: size}
	// The initial 109 FAT sector IDs are in the header. Further IDs
	// occupy DIFAT sectors whose last word links to the next sector.
	ids := words(data[76:512])
	next := le.Uint32(data[68:])
	used := map[uint32]bool{}
	for range le.Uint32(data[72:]) {
		if used[next] {
			return nil, fmt.Errorf("cyclic DIFAT")
		}
		used[next] = true
		block, err := s.get(next)
		if err != nil {
			return nil, err
		}
		ids = append(ids, words(block[:size-4])...)
		next = le.Uint32(block[size-4:])
	}
	count := le.Uint32(data[44:])
	if uint64(count) > uint64(len(ids)) {
		return nil, fmt.Errorf("missing FAT sectors")
	}
	for _, id := range ids[:count] {
		if used[id] {
			return nil, fmt.Errorf("duplicate FAT sector %d", id)
		}
		used[id] = true
		block, err := s.get(id)
		if err != nil {
			return nil, err
		}
		s.fat = append(s.fat, words(block)...)
	}
	s.used = make([]bool, len(s.data)/size)
	for id := range used {
		s.used[id] = true
	}
	dir, err := s.read(le.Uint32(data[48:]), 0, true)
	if err != nil {
		return nil, err
	}
	if len(dir) < 128 || dir[66] != 5 {
		return nil, fmt.Errorf("missing OLE root")
	}
	streamSize := func(entry []byte) uint64 {
		if version == 3 {
			return uint64(le.Uint32(entry[120:]))
		}
		return le.Uint64(entry[120:])
	}
	// Reserve the mini stream and its table even when Workbook uses
	// regular sectors. No regular sector can belong to both streams.
	var table, mini []byte
	if count := le.Uint32(data[64:]); count != 0 {
		table, err = s.read(le.Uint32(data[60:]), uint64(count)*uint64(size), false)
		if err != nil {
			return nil, err
		}
	}
	if length := streamSize(dir); length != 0 {
		// 只在副本中登记迷你流扇区。原始 FAT、目录和 miniFAT 仍不可重用。
		root := s
		if allowOverlap {
			root.used = append([]bool(nil), s.used...)
		}
		// 某些生成器把迷你流末尾链接到了 Workbook。兼容模式仍遍历
		// 整条链以检查循环和越界，只使用根目录声明的前缀。
		mini, err = root.read(le.Uint32(dir[116:]), 0, true)
		if err != nil {
			return nil, err
		}
		// Some writers overstate the root length. The chain still bounds
		// the available bytes, and the Workbook chain is checked separately.
		if len(mini) == 0 {
			return nil, fmt.Errorf("missing OLE mini stream sectors")
		}
		if !allowOverlap && uint64(len(mini)-size) >= length {
			return nil, fmt.Errorf("OLE chain exceeds stream size")
		}
		mini = mini[:min(uint64(len(mini)), length)]
	}
	// Only search the root's sibling tree, excluding embedded objects.
	pending := []uint32{le.Uint32(dir[76:])}
	visited := map[uint32]bool{}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if id == 0xffffffff {
			continue
		}
		if visited[id] || uint64(id) >= uint64(len(dir)/128) {
			return nil, fmt.Errorf("invalid OLE directory index %d", id)
		}
		visited[id] = true
		entry := dir[int(id)*128:][:128]
		pending = append(pending, le.Uint32(entry[68:]), le.Uint32(entry[72:]))
		n := int(le.Uint16(entry[64:]))
		if entry[66] != 2 || n < 2 || n > 64 || n%2 != 0 {
			continue
		}
		units := make([]uint16, n/2-1)
		for i := range units {
			units[i] = le.Uint16(entry[i*2:])
		}
		name := string(utf16.Decode(units))
		if !strings.EqualFold(name, "Workbook") && !strings.EqualFold(name, "Book") {
			continue
		}
		start, length := le.Uint32(entry[116:]), streamSize(entry)
		if length >= 4096 {
			return s.read(start, length, false)
		}
		return (sectors{data: mini, size: 64, fat: words(table)}).read(start, length, false)
	}
	return nil, fmt.Errorf("missing Workbook stream")
}
