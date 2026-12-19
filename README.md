# xlrd-go

xlrd-go 是一个用 Go 标准库实现的 Excel `.xls` 读取库，以 Python xlrd 2.0.2 为行为基准。支持 Excel 97–2003（BIFF8），也可读取早期 BIFF 工作表。运行时无需 Python。

## 读取示例

在导入 `github.com/shenjiayee/xlrd-go`（包名 `xlrd`）和 `fmt` 后，可在函数中调用以下代码。

```go
book, err := xlrd.Open("testdata/basic.xls")
if err != nil {
    panic(err)
}
for _, sheet := range book.Sheets {
    fmt.Println(sheet.Name, sheet.NRows, sheet.NCols)
    for row := 0; row < sheet.NRows; row++ {
        for col := 0; col < sheet.NCols; col++ {
            cell := sheet.Cell(row, col)
            fmt.Println(row, col, cell.Type, cell.Value)
        }
    }
}
```

工作表保持原顺序，坐标从 0 开始。行列范围由已读取的单元格决定，保留中间空行及空表。缺失或越界坐标返回 `Cell{Type: xlrd.Empty, Value: ""}`。文本为 `string`，数字为 `float64`，布尔值（0 或 1）和错误码为 `int`。

## 常用接口

| 接口 | 行为 |
| --- | --- |
| `xlrd.OpenBytes(data)` | 从内存中的完整 XLS 文件读取工作簿 |
| `book.SheetByName(name)` | 按名称精确匹配，返回工作表和是否找到 |
| `sheet.Row(i)` | 返回补齐至 `NCols` 的行副本，行号越界时返回 `nil` |
| `sheet.Column(j)` | 返回补齐至 `NRows` 的列副本，列号越界时返回 `nil` |
| `sheet.Cells()` | 按行、列升序遍历有值的单元格，跳过格式空格，保留公式返回的空字符串 |
| `sheet.Visibility` | 0 表示可见，1 表示隐藏，2 表示深度隐藏 |
| `sheet.MergedCells` | 合并区域的行列起点包含在内，终点不包含在内。值保留在左上角，合并范围不会扩展数据行列数 |

## 按需加载和行长度

`OpenWithOptions` 和 `OpenBytesWithOptions` 的零值选项与默认读取一致。下面的例子只解析第一张表。

```go
book, err := xlrd.OpenWithOptions("testdata/layout.xls", xlrd.Options{
    OnDemand: true, FormattingInfo: true, RaggedRows: true,
})
if err != nil {
    panic(err)
}
defer book.Close()
fmt.Println(book.SheetNames())
sheet, err := book.SheetByIndex(0)
if err != nil {
    panic(err)
}
for i, row := range sheet.Rows() {
    fmt.Println(i, len(row))
}
```

- `OnDemand` 对 BIFF5 及以上生效，整个工作簿流仍保存在内存中。未加载的 `book.Sheets[i]` 为 `nil`。用 `SheetLoaded(i)` 检查状态，调用 `SheetByIndex(i)` 获取解析错误。加载、卸载和关闭需串行执行。
- `UnloadSheet(i)` 释放工作簿对该表的引用，已有指针仍可用。`Close()` 后未加载的表无法再加载，会返回 `ErrReleased`。
- `FormattingInfo` 保留带格式的空单元格类型 `Blank`，并将这类单元格及合并区域计入尺寸。`Cells()` 仍跳过空格。
- `RaggedRows` 允许每行有独立长度，使用 `RowLen(i)` 查询。`CellAt(i, j)` 支持负索引并返回是否在范围内。`RowSlice`、`RowTypes`、`RowValues` 及对应的 `Col` 方法接受行号或列号、起点和不含在内的终点。
- `IgnoreWorkbookCorruption` 仅放宽 Workbook 流与根迷你流的扇区重叠检查。默认拒绝这类文件。

## 日期和公式

日期和时间单元格的类型为 `xlrd.Date`，值保留 Excel 原始序列号（`float64`）。`book.DateTime` 根据 `book.DateMode` 选择 1900 或 1904 日期系统，返回毫秒精度的 `time.Time`。Excel 没有时区，转换时用 UTC 表示原始钟面时间。

```go
if cell.Type == xlrd.Date {
    dt, err := book.DateTime(cell.Value.(float64))
    if err != nil {
        panic(err)
    }
    fmt.Println(dt.Format("2006-01-02 15:04:05"))
}
```

`book.AsTuple` 返回精确到秒的年月日时分秒，纯时间的年月日均为零。按 xlrd 约定，1900 日期系统的第 1 至 60 天会返回 `ErrDateAmbiguous`。逆转换可使用 `book.FromTuple`、`book.DateSerial` 和 `xlrd.TimeSerial`。

公式读取文件中保存的缓存结果，不重新计算。工作簿未重新计算时，缓存可能过期或为空。公式返回的空字符串类型为 `xlrd.Text`，普通空单元格为 `xlrd.Empty`。

### 查看公式和定义名称

`sheet.Cell` 的公式缓存取值行为原样移植自 Python xlrd 2.0.2。Go 扩展接口 `sheet.FormulaAt` 可区分公式和普通值，按需反编译 BIFF 令牌。以 `testdata/dates.xls` 的第二张表为例：

```go
sheet := book.Sheets[1]
if f, ok := sheet.FormulaAt(2, 0); ok {
    fmt.Println(sheet.Cell(2, 0).Value) // 3
    if f.Err == nil {
        fmt.Println(f.Text) // 1.0+2.0
    } else {
        fmt.Println(f.Err)
    }
}
```

- `ok` 表示该位置存在公式。反编译得到的 `Text` 不含等号，数字格式和空白可能与用户输入时不同。遇到未支持的令牌时，检查 `Err`。原始令牌流可从 `Tokens` 取得。
- BIFF5、7、8 外部区域引用以 `<<external>>!` 标识。`Reference.External` 为真时，BIFF8 可按 `BookIndex` 查询 `book.SupportingBooks`。BIFF5/7 的 `BookIndex` 为 -1，`LegacyExternSheet` 保留从 1 开始的外部表序号。库不会打开外部文件。
- `References` 保存直接引用的单元格和区域，工作表、行、列区间都采用左闭右开。名称操作数通过 `NameIndexes` 指向 `book.Names`。
- `Shared` 和 `Array` 标识共享公式及数组公式。`Group` 是覆盖区域，`GroupTokens` 是组定义。共享公式的相对引用按查询坐标展开。
- BIFF8 模拟运算表的 `Table` 保存输入单元格及变量方向，覆盖区域见 `Group`。这类记录没有普通公式文本，读取结果仍用 `sheet.Cell`。自然语言公式的标签位置见 `Labels`，存在显式区域时 `Text` 用区域地址表示。
- 隐式标签以单引号包围的缓存文字表示，不推断数据区域。找不到标签文字时可检查 `Err` 和 `Labels`。已删除的标签显示为 `#REF!`，索引见 `DeletedLabels`。BIFF2–4 的外部表引用使用 `<<external>>!` 占位符，无法据此确定目标文件。
- `book.LookupName("Sales", 0)` 忽略大小写，优先查第一张表的局部名称，再查全局名称。传入 `-1` 仅查全局。名称的 `Cell()`、`Area()` 分别用于单个绝对单元格和单个绝对区域，多个区域可查 `Ranges`。相对名称没有固定基点，按 R1C1 表示。
- `name.Area2D(true)` 返回工作表、裁剪至工作表尺寸的区域和错误。区域完全在数据之外时，返回的宽度或高度可为零。传入 `false` 保留原始坐标。未指定目标表的二维名称引用带有 `SheetRelative` 标记，不能作为固定区域读取。
- `DefinedName.Value` 仅对支持的常量、运算及部分 `IF`、`CHOOSE` 表达式求值。错误常量类型为 `xlrd.FormulaErrorCode`，可用 `xlrd.ErrorText(int(code))` 查询。未求值时为 `nil`，不影响单元格缓存。函数名可反编译不代表有对应的计算实现。

## 样式和工作表属性

用 `sheet.StyleAt(row, col)` 查询单元格的 XF 样式。即使空单元格不计入数据范围，也可以读取其格式。查找顺序为单元格、行、列、默认样式。样式表缺少对应索引时返回 `false`。

```go
if xf, ok := sheet.StyleAt(0, 0); ok {
    pattern, _ := book.NumberFormat(xf.FormatID)
    fmt.Println(pattern, xf.Alignment, xf.Border, xf.Fill)
    if int(xf.FontIndex) < len(book.Fonts) {
        font := book.Fonts[xf.FontIndex]
        fmt.Println(font.Name, float64(font.Height)/20, font.Bold)
        if rgb, found := book.Palette[font.Color]; found {
            fmt.Printf("#%06X\n", rgb)
        }
    }
}
```

- `book.XFs` 保存扩展格式记录，包含父样式、属性标记、保护、对齐、填充和边框。`book.Formats` 保存文件中声明的数字格式。`book.NumberFormat` 同时查询内置格式。
- `sheet.RowInfo` 和 `sheet.ColInfo` 按行列号记录高度、宽度、隐藏状态及分组信息。行高单位为 1/20 磅，`sheet.ColWidth(j)` 返回的列宽单位为 1/256 字符。
- `sheet.Pane.Frozen` 为真时，`X` 是冻结列数，`Y` 是冻结行数。
- `sheet.NoteAt(i, j)` 返回批注和是否找到。`sheet.HyperlinkAt(i, j)` 查找覆盖该位置的超链接。库只读取链接信息，不访问目标。

- `sheet.RichText(i, j)` 和 `sheet.NoteRichText(i, j)` 分别返回单元格及批注的字体分段。BIFF8 的 `Offset` 按 UTF-16 码元计数，不能直接用作 Go 字符串字节下标。
- `sheet.EffectiveStyleAt` 合并父样式属性，`book.NamedStyles` 按名称查找样式。`sheet.View` 保存网格线和缩放信息，`HorizontalPageBreaks`、`VerticalPageBreaks` 的起止位置均包含在内。

## 兼容范围

支持 OLE 容器及独立 BIFF 流。`book.BIFFVersion` 采用 xlrd 的版本编号。BIFF4、5 和 8 已用外部工作簿对照过，BIFF2、3、4W 和 7 主要由构造记录测试覆盖。旧版支持 GBK、Big5、日文、韩文和多种单字节代码页，未声明代码页时按 Latin-1 读取。BIFF4W 的工作簿级格式表取最后一个工作表的格式表。

读取时文件会整体加载到内存，单元格按稀疏行存储。处理稀疏表时可使用 `for pos, cell := range sheet.Cells()`，通过 `pos.Row` 和 `pos.Col` 获取原始坐标。

暂不支持加密文件和 `.xlsx`。本库不执行宏、不重算公式、不渲染显示格式，也不提供写入功能。

`InspectFile` 和 `InspectFormat` 可识别 XLS、XLSX、XLSB、ODS 和普通 ZIP 的文件特征。排查 BIFF 文件时可使用 `CountRecords`、`Dump` 和 `HexDump`，转储内容可能包含原始数据。

[移植清单](doc/porting-status.md) · [开发指南](doc/development.md)

## 许可证

xlrd-go 采用 [BSD 三条款许可证](LICENSE)。Python xlrd 2.0.2 中的早期代码另有许可和署名要求，详见[完整上游许可](UPSTREAM-LICENSE.txt)。

This product includes software developed by David Giffin <david@giffin.org>.
