package xlrd

import (
	"bytes"
	"os"
	"testing"
)

// The xlwt fixtures use regular sectors. Build a small fragmented stream
// to exercise the two allocation tables used by short OLE streams.
func TestMiniStream(t *testing.T) {
	data := make([]byte, 5*512)
	copy(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1})
	for pos, n := range map[int]uint16{26: 3, 28: 0xfffe, 30: 9, 32: 6} {
		le.PutUint16(data[pos:], n)
	}
	for pos, n := range map[int]uint32{44: 1, 48: 1, 56: 4096, 60: 2, 64: 1, 68: endChain, 76: 0} {
		le.PutUint32(data[pos:], n)
	}
	fat, dir, miniFat, mini := data[512:], data[1024:], data[1536:], data[2048:]
	le.PutUint32(fat, 0xfffffffd)
	for _, offset := range []int{4, 8, 12} {
		le.PutUint32(fat[offset:], endChain)
	}
	dir[66] = 5
	le.PutUint32(dir[76:], 1)
	le.PutUint32(dir[116:], 3)
	le.PutUint32(dir[120:], 192)
	entry := dir[128:]
	for i, c := range "Workbook" {
		le.PutUint16(entry[2*i:], uint16(c))
	}
	le.PutUint16(entry[64:], 18)
	entry[66] = 2
	le.PutUint64(entry[68:], 0xffffffffffffffff)
	le.PutUint32(entry[116:], 2)
	le.PutUint32(entry[120:], 70)
	le.PutUint32(miniFat[8:], 0)
	le.PutUint32(miniFat, endChain)
	copy(mini[128:], bytes.Repeat([]byte{42}, 64))
	copy(mini, "finish")
	got, err := workbookStream(data)
	if err != nil || !bytes.Equal(got, append(bytes.Repeat([]byte{42}, 64), "finish"...)) {
		t.Fatalf("mini stream: %x %v", got, err)
	}
	le.PutUint32(dir[120:], 1024)
	if larger, err := workbookStream(data); err != nil || !bytes.Equal(larger, got) {
		t.Fatalf("overstated root mini stream length: %x %v", larger, err)
	}
	le.PutUint32(miniFat[8:], 8)
	if _, err := workbookStream(data); err == nil {
		t.Fatal("accepted Workbook sector outside the allocated mini stream")
	}
	le.PutUint32(miniFat[8:], 0)
	le.PutUint32(dir[120:], 192)
	le.PutUint32(miniFat, 2)
	if _, err := workbookStream(data); err == nil {
		t.Fatal("accepted cyclic mini chain")
	}
	le.PutUint32(miniFat, endChain)
	// Point the root mini stream at the already claimed directory sector.
	le.PutUint32(dir[116:], 1)
	if _, err := workbookStream(data); err == nil {
		t.Fatal("accepted overlapping directory and mini stream")
	}
}

func TestSheetBoundaries(t *testing.T) {
	data, err := os.ReadFile("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := workbookStream(data)
	if err != nil {
		t.Fatal(err)
	}
	r := records(stream)
	var offsets [][]byte
	for len(offsets) < 2 {
		id, b, err := r.next()
		if err != nil {
			t.Fatal(err)
		}
		if id == 0x85 {
			offsets = append(offsets, b[:4])
		}
	}
	first, second := le.Uint32(offsets[0]), le.Uint32(offsets[1])
	le.PutUint32(offsets[0], second)
	le.PutUint32(offsets[1], first)
	book, err := parseBook(stream)
	if err != nil || book.Sheets[0].NRows != 0 || book.Sheets[1].NRows != 3 {
		t.Fatalf("reordered sheets: %v", err)
	}
	le.PutUint32(offsets[1], second)
	if _, err := parseBook(stream); err == nil {
		t.Fatal("accepted duplicate sheet offset")
	}
	le.PutUint32(offsets[1], first)
	if le.Uint16(stream[second-4:]) != 0xa {
		t.Fatal("fixture EOF missing")
	}
	le.PutUint16(stream[second-4:], 0)
	if _, err := parseBook(stream); err == nil {
		t.Fatal("accepted missing sheet EOF")
	}
}
