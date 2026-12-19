# xlrd-go 开发指南

以 Python xlrd 2.0.2 为行为基准。普通 Go 测试只使用仓库内样本，扩展对照使用本地 Python 环境。

## 本地开发

在项目根目录执行以下命令。Python 样本校验需先按下文准备虚拟环境。

```powershell
go version
.\.venv\Scripts\python.exe scripts/reference.py
go test -count=1 ./...
go vet ./...
```

Go 版本要求见 go.mod。运行普通 Go 测试无需安装 Python。

Python 3.12 环境仅用于对照。重建时运行以下命令。

```powershell
py -3.12 -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements.txt
```

## 当前实现

1. `ole.go` 从 OLE 复合文档取出 Workbook 流，检查扇区边界和循环引用。
2. `book.go` 解析 BOF 和 BOUNDSHEET，按原顺序读取工作表。`strings.go` 处理 SST 和 CONTINUE 中的共享字符串。
3. `sheet.go` 解析工作表、合并区域及单元格。工作表按标签顺序返回，读取边界按文件中的物理偏移计算。
4. `formula.go` 读取 FORMULA 缓存和后续 STRING。`date.go` 结合 XF、FORMAT 识别日期，按 DATEMODE 转换序列号。相关 Python 实现位于 `.venv/Lib/site-packages/xlrd/` 的 sheet.py、formatting.py 和 xldate.py。
5. `cells.go` 在每个有数据的行中按列号排列单元格，数字保存原始位，文本引用字符串表。`style.go` 和 `defaults.go` 处理 XF、字体和调色板。`layout.go` 处理行列和窗格。`annotations.go` 处理链接、提示和批注。
6. `legacy.go` 识别旧版 BOF、独立工作表和 BIFF2 单元格属性。旧版代码页查找表由 Python 标准库生成，通过 Go embed 编入库。仅修改编码支持时需要运行 `.\.venv\Scripts\python.exe scripts/codepages.py` 重建 `internal/codepages/tables.bin`。
7. `formula.go` 原样移植 xlrd 2.0.2 的公式缓存读取行为。`formula_info.go` 在读取字符串缓存前保留共享或数组定义。`decompile.go` 用栈还原表达式，`reference.go` 解析坐标，`names.go` 和 `name_value.go` 处理定义名称、引用及部分常量求值。令牌长度和函数元数据来自 xlrd 的 formula.py，运行 `.\.venv\Scripts\python.exe scripts/formula_tables.py` 后执行 `gofmt -w formula_tables.go` 可以重建。

## 源码核对

[移植清单](porting-status.md)按模块记录实现和差异。[源码索引](upstream-inventory.md)由已安装的 xlrd 源码及同版本源码包中的测试生成。将 2.0.2 源码 ZIP 放在下列路径后可重建索引。记录名称表只在更新上游映射时重建。

```powershell
.\.venv\Scripts\python.exe scripts/audit.py "$env:TEMP\xlrd-tests-2.0.2.zip"
.\.venv\Scripts\python.exe scripts/record_tables.py
gofmt -w record_tables.go
```

## 回归约定

- `testdata/basic.xls` 由 xlwt 生成，再由 xlrd 读取。basic.json 按工作表顺序记录 name 和 rows，每格为 [ctype, value]，布尔真为 [4, 1]，空格为 [0, ""]。
- fixture_test.go 检查容器和基准文件结构，并调用 Open 逐格比较类型和值，失败时输出工作表名和坐标。
- `testdata/dates.xls` 覆盖 1904 日期系统、内置及自定义格式、隐藏表与合并区域。xlwt 默认不计算公式，生成脚本给六个公式写入预设缓存，再由 xlrd 读取。单元格按默认模式对照，合并区域另用 `formatting_info=True` 获取。
- `testdata/styled.xls` 覆盖自定义颜色、数字格式、字体、填充、边框、保护、对齐、带样式的空单元格、隐藏行列和冻结窗格。
- `testdata/layout.xls` 覆盖分段字体、网格线、分页符和命名样式。日期时间回归数据见 `testdata/upstream_dates.tsv`。
- 普通校验只读。主动更新时给 `scripts/reference.py` 传入 `--generate`、`--generate-dates`、`--generate-styled` 或 `--generate-layout` 分别重建 basic、dates、styled 或 layout 样本。重建会覆盖对应的 XLS 和 JSON，需检查差异。
- 用 `go test -fuzz=FuzzWorkbook -fuzztime=30s` 检查损坏输入，种子包含完整 OLE 文件和提取的 BIFF 流。
- 用 `go test -fuzz=FuzzFormula -fuzztime=30s` 检查 BIFF 各版本的公式令牌。公式反编译出错时仍应能读取完整缓存。
- 原库许可保存在 [上游许可](../UPSTREAM-LICENSE.txt)。参考实现或移植代码时保留相应声明。

## 扩展兼容性检查

公式对照使用 xlrd 2.0.2 的内部接口。对 BIFF5 及以上工作簿核对 FORMULA 的令牌字节，并在原库能还原普通表达式时核对文本。对于定义名称，核对名称、作用域、隐藏及内置标记和令牌，对可解析结果进一步核对值、错误码、引用及裁剪坐标。外部表坐标按 xlrd 的负索引约定比较，Go 单测另查原始链接序号。共享和数组公式另由 `TestGroupFormulas` 覆盖。

`scripts/formula_cases.py` 调用 xlrd 的公式函数，生成 27 组 BIFF5/7 引用和 BIFF8 名称表达式，运行会覆盖 `testdata/formula_cases.json`。普通 Go 测试只读取快照。

`TestCompatibility` 逐文件调用 `scripts/compare.py`。普通模式核对值、类型、维度、链接、批注及字体分段。保留格式时核对 XF、字体、调色板、行列属性、视图和分页符。另对两种模式分别开启不等长行，逐行比较长度。`corrupted_error.xls` 在对照中启用恢复，默认拒绝行为由 `TestUpstreamOptions` 检查。外部工作簿无需提交到仓库。默认使用项目的 Python 环境，其他环境可设置 `XLRD_PYTHON`。

```powershell
$env:XLRD_SAMPLES = "$PWD\testdata"
go test -run 'TestCompatibility|TestUpstreamOptions|TestExtraFormulaSamples' -count=1 -v
Remove-Item Env:XLRD_SAMPLES
go test -run '^$' -bench DenseSheet -benchmem -count=3
```

将样本目录换为 [xlrd 2.0.2 的 tests/samples](https://github.com/python-excel/xlrd/tree/2.0.2/tests/samples) 可复核 12 份上游样本。另验证了 [Apache POI 的 spreadsheet 测试目录](https://github.com/apache/poi/tree/trunk/test-data/spreadsheet) 中的 DrawingAndComments、HyperlinksOnManySheets、SimpleWithComments、WithHyperlink、WithTwoHyperLinks、chinese-provinces、comments、testEXCEL_4、testEXCEL_5 和 testEXCEL_95 共 10 份 XLS 文件。

另将 [testArraysAndTables.xls](https://github.com/apache/poi/blob/trunk/test-data/spreadsheet/testArraysAndTables.xls) 放入 XLRD_SAMPLES 指定的目录。TestExtraFormulaSamples 会检查 8 组公式的覆盖范围和输入位置，TestCompatibility 同时核对单元格缓存。该样本独立于原有 22 份外部文件。

`BenchmarkDenseSheet` 使用 10,000 行、每行 10 个相邻 RK 数字的合成工作表流。它只测量工作表解析，不含磁盘读取及容器解析。报告中的 B/op 是每轮累计分配字节数，不能用来推断峰值内存。
