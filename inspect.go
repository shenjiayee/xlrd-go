package xlrd

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"strings"
)

// InspectFormat 依照 xlrd.inspect_format 检查文件签名和 ZIP 目录。
// 空字符串表示未知格式，识别格式不代表支持解析。
func InspectFormat(data []byte) (string, error) {
	return inspect(bytes.NewReader(data), int64(len(data)))
}

func InspectFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", err
	}
	return inspect(f, stat.Size())
}

func inspect(src io.ReaderAt, size int64) (string, error) {
	var header [8]byte
	n, err := src.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return "", err
	}
	if string(header[:n]) == "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" {
		return "xls", nil
	}
	if string(header[:4]) != "PK\x03\x04" {
		return "", nil
	}
	z, err := zip.NewReader(src, size)
	if err != nil {
		return "", err
	}
	kind := "zip"
	for _, f := range z.File {
		switch strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/")) {
		case "xl/workbook.xml":
			return "xlsx", nil
		case "xl/workbook.bin":
			kind = "xlsb"
		case "content.xml":
			if kind == "zip" {
				kind = "ods"
			}
		}
	}
	return kind, nil
}
