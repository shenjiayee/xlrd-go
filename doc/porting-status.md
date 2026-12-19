# xlrd 2.0.2 移植清单

目标是用 Go 标准库读取未加密 XLS，保持 xlrd 的数据语义。对照基准见[源码索引](upstream-inventory.md)，覆盖 10 个模块和 12 个测试文件。索引列出 84 个测试定义，下面按行为归组，尚未逐个复刻全部 Python 断言。

## 模块与实现

| 上游模块 | Go 实现 | 验证范围与差异 |
| --- | --- | --- |
| `__init__.py` | book.go、inspect.go、diagnostics.go | 已测路径、字节输入、容器识别和记录统计。ZIP 类表格只识别格式。 |
| `biffh.py` | strings.go、richtext.go、diagnostics.go、record_tables.go | 已测 Unicode、续记录、分段字体和十六进制输出。诊断输出使用 Go 的 io.Writer。 |
| `book.py` | book.go、options.go、names.go、legacy.go | 已测标签顺序、名称、SST、区域设置、按需加载及释放。源流驻留内存，加载与卸载需串行使用。 |
| `compdoc.py` | ole.go | 已测普通流、迷你流、越界、循环及特定重叠恢复。仅提取工作簿流，未提供通用 OLE 目录接口。 |
| `formatting.py` | style.go、defaults.go、named_style.go | 已对照 XF、字体、调色板和命名样式。父样式合并由 EffectiveStyleAt 提供，原始 XF 单独保留。 |
| `formula.py` | formula_info.go、decompile.go、reference.go、array.go、name_value.go、formula_tables.go、formula_special.go | 已测常用表达式、共享公式、数组、定义名称及 BIFF5/7/8 外部引用。Go 扩展支持显式标签区域和 BIFF8 模拟运算表元数据。 |
| `sheet.py` | sheet.go、cells.go、access.go、layout.go、window.go、annotations.go、formula.go | 已测值、格式空格、切片、合并区域、视图、分页符、链接、批注和公式缓存。未实现通用绘图对象解析。 |
| `xldate.py` | date.go、date_tuple.go | 两套日期系统、歧义日期、时间及逆转换已测，含 43 组上游日期时间数据。 |
| `info.py` | README.md、go.mod | 文档标明参考版本，Go 模块版本独立维护。 |
| `timemachine.py` | Go 标准库及 internal/codepages | Python 版本兼容层不适用。旧版字符集用内嵌表解码。 |

## 上游测试对应关系

| 上游测试文件 | Go 验证入口 |
| --- | --- |
| test_biffh.py | access_test.go 的记录诊断测试 |
| test_cell.py、test_formats.py | fixture_test.go、metadata_test.go、compat_test.go |
| test_formulas.py | formula_info_test.go、extended_formula_test.go、formula_special_test.go、compat_test.go |
| test_ignore_workbook_corruption_error.py | options_test.go 的 TestUpstreamOptions 和 compat_test.go 的恢复模式 |
| test_inspect.py、test_open_workbook.py | options_test.go、book_test.go、formula_info_test.go |
| test_missing_records.py | legacy_test.go、metadata_test.go 和外部样本的 XF、视图对照 |
| test_sheet.py、test_workbook.py | access_test.go、book_test.go、options_test.go |
| test_xldate.py、test_xldate_to_datetime.py | date_tuple_test.go、book_test.go |

## 兼容性边界

- 公式单元格的缓存读取行为原样移植自 Python xlrd 2.0.2。缓存可能为空或过期。FormulaAt 反编译失败时可查看 Err 和 Tokens，单元格值仍按缓存读取。工作表公式重算不在 xlrd 的读取职责内。
- 外部引用保留元数据，绝不访问目标。BIFF5/7 通过构造记录验证外部表、外部名称、已删除工作表和本地名称。旧版外部表保留序号，不解析目标文件路径。
- xlrd 2.0.2 遇到 tExtended 会停止反编译。Go 扩展按 [PtgElfRadical](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/dc352cde-62fc-4c68-99fd-186d6bc4d610) 和 [PtgElfRadicalS](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/e3112a89-f771-4043-82a9-18b3d4c1e137) 读取显式区域。隐式标签从当前表读取文字，保留坐标，不推断数据范围。已删除标签保留索引并显示为 #REF!。早期 tSheet 和 tEndSheet 之间的单元格及区域标记为外部引用，未解析文件路径。上述隐式标签、删除和早期边界行为由构造记录验证。
- BIFF8 [Table](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/2e33c7ad-8a8a-4abc-b36f-01c682ad2eb9) 使用 Apache POI 的 testArraysAndTables.xls 单独验证 3 组模拟运算表的 39 个单元格和 5 组数组公式的 25 个单元格。已删除输入和异常范围用构造记录验证。定义名称只对部分常量运算、条件和引用求值。
- BIFF4、5、8 有真实样本对照。BIFF2、3、4W、7 主要靠构造记录验证，仍需更多真实文件核对旧代码页及跨表引用。
- Python 的切片和索引操作映射为 Go 方法。Cell 越界返回空值，CellAt 可检查是否越界。默认加载可直接遍历 Sheets，按需加载应使用 SheetByIndex。
- 文件读取以 XLS 为限。加密、写入、宏执行和格式渲染均不支持。

## 复核范围

按[开发指南](development.md)运行。Windows amd64 上执行 Go 测试和 Python 对照。4 份仓库样本及 22 份外部样本覆盖普通、保留格式、不等长行和后两者组合。外部样本中 21 份直接读取，corrupted_error.xls 默认拒绝，开启重叠恢复后对照 9 张工作表。Linux amd64、macOS arm64、Windows 386 只验证交叉编译。

22 份外部文件包含 68 张表。对照 452 条公式的原始令牌，其中 436 条可直接用 xlrd 对照文本。其余 16 条由 TestExtraFormulaSamples 检查，包括 profiles.xls 的 14 条相对跨表引用、namesdemo.xls 的标签引用和 invalid_formula.xls 的数组名称引用。286 个名称核对基础信息及令牌，其中 99 个核对文本和结果，14 个额外核对裁剪后的区域。

源码及测试数据归属见[上游许可](../UPSTREAM-LICENSE.txt)。
