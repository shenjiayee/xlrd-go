package xlrd_test

import (
	"github.com/shenjiayee/xlrd-go"
	"fmt"
)

func ExampleOpen() {
	book, err := xlrd.Open("testdata/basic.xls")
	if err != nil {
		panic(err)
	}
	for _, sheet := range book.Sheets {
		fmt.Println(sheet.Name, sheet.NRows, sheet.NCols)
		for pos, cell := range sheet.Cells() {
			fmt.Println(pos.Row, pos.Col, cell.Value)
		}
	}
	// Output:
	// 数据 3 3
	// 0 0 你好
	// 0 1 42.5
	// 0 2 1
	// 2 1 尾行
	// Empty 0 0
}

func ExampleOpenWithOptions() {
	book, err := xlrd.OpenWithOptions("testdata/layout.xls", xlrd.Options{OnDemand: true})
	if err != nil {
		panic(err)
	}
	defer book.Close()
	fmt.Println(book.SheetNames(), book.SheetLoaded(0))
	s, err := book.SheetByIndex(0)
	if err != nil {
		panic(err)
	}
	fmt.Println(s.Cell(0, 0).Value, s.RichText(0, 0))
	// Output:
	// [布局] false
	// 金额123元 [{2 8} {5 7}]
}

func ExampleSheet_StyleAt() {
	book, err := xlrd.Open("testdata/styled.xls")
	if err != nil {
		panic(err)
	}
	style, ok := book.Sheets[0].StyleAt(0, 0)
	if ok && int(style.FontIndex) < len(book.Fonts) {
		font := book.Fonts[style.FontIndex]
		pattern, _ := book.NumberFormat(style.FormatID)
		fmt.Println(font.Name, font.Bold, pattern)
	}
	// Output:
	// Arial true 0.000 "kg"
}
