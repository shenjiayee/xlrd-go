# xlrd 2.0.2 源码索引

由 scripts/audit.py 生成。实现状态和验证依据见[移植清单](porting-status.md)。

共 10 个模块、33 个顶层类、76 个模块函数、97 个直接定义的方法、218 个模块级简单赋值名称。上游 12 个测试文件包含 84 个测试定义。

统计仅覆盖静态声明，不展开运行时绑定、嵌套函数、条件分支和参数化实例。测试定义数量不等于通过数量。

## __init__.py

- 模块函数　`inspect_format`、`open_workbook`、`dump`、`count_records`
- 模块赋值　`FILE_FORMAT_DESCRIPTIONS`、`PEEK_SIZE`、`ZIP_SIGNATURE`

## biffh.py

- 模块函数　`is_cell_opcode`、`upkbits`、`upkbitsL`、`unpack_string`、`unpack_string_update_pos`、`unpack_unicode`、`unpack_unicode_update_pos`、`unpack_cell_range_address_list_update_pos`、`hex_char_dump`、`biff_dump`、`biff_count_records`
- 模块赋值　`BIFF_FIRST_UNICODE`、`DATEFORMAT`、`DEBUG`、`NUMBERFORMAT`、`WBKBLOBAL`、`WRKSHEET`、`XL_ARRAY`、`XL_ARRAY2`、`XL_BLANK`、`XL_BLANK_B2`、`XL_BOF`、`XL_BOOLERR`、`XL_BOOLERR_B2`、`XL_BOTTOMMARGIN`、`XL_BOUNDSHEET`、`XL_BOUNDSHEET_CHART`、`XL_BOUNDSHEET_VB_MODULE`、`XL_BOUNDSHEET_WORKSHEET`、`XL_BUILTINFMTCOUNT`、`XL_CF`、`XL_CODEPAGE`、`XL_COLINFO`、`XL_COLUMNDEFAULT`、`XL_COLWIDTH`、`XL_CONDFMT`、`XL_CONTINUE`、`XL_COUNTRY`、`XL_DATEMODE`、`XL_DEFAULTROWHEIGHT`、`XL_DEFCOLWIDTH`、`XL_DIMENSION`、`XL_DIMENSION2`、`XL_EFONT`、`XL_EOF`、`XL_EXTERNNAME`、`XL_EXTERNSHEET`、`XL_EXTSST`、`XL_FEAT11`、`XL_FILEPASS`、`XL_FONT`、`XL_FONT_B3B4`、`XL_FOOTER`、`XL_FORMAT`、`XL_FORMAT2`、`XL_FORMULA`、`XL_FORMULA3`、`XL_FORMULA4`、`XL_FORMULA_OPCODES`、`XL_GCW`、`XL_HCENTER`、`XL_HEADER`、`XL_HLINK`、`XL_HORIZONTALPAGEBREAKS`、`XL_INDEX`、`XL_INTEGER`、`XL_IXFE`、`XL_LABEL`、`XL_LABELRANGES`、`XL_LABELSST`、`XL_LABEL_B2`、`XL_LEFTMARGIN`、`XL_MERGEDCELLS`、`XL_MSO_DRAWING`、`XL_MSO_DRAWING_GROUP`、`XL_MSO_DRAWING_SELECTION`、`XL_MULBLANK`、`XL_MULRK`、`XL_NAME`、`XL_NOTE`、`XL_NUMBER`、`XL_NUMBER_B2`、`XL_OBJ`、`XL_PAGESETUP`、`XL_PALETTE`、`XL_PANE`、`XL_PRINTGRIDLINES`、`XL_PRINTHEADERS`、`XL_QUICKTIP`、`XL_RIGHTMARGIN`、`XL_RK`、`XL_ROW`、`XL_ROW_B2`、`XL_RSTRING`、`XL_SCL`、`XL_SHEETHDR`、`XL_SHEETPR`、`XL_SHEETSOFFSET`、`XL_SHRFMLA`、`XL_SST`、`XL_STANDARDWIDTH`、`XL_STRING`、`XL_STRING_B2`、`XL_STYLE`、`XL_SUPBOOK`、`XL_TABLEOP`、`XL_TABLEOP2`、`XL_TABLEOP_B2`、`XL_TOPMARGIN`、`XL_TXO`、`XL_UNCALCED`、`XL_UNKNOWN`、`XL_VCENTER`、`XL_VERTICALPAGEBREAKS`、`XL_WINDOW2`、`XL_WINDOW2_B2`、`XL_WORKBOOK_GLOBALS`、`XL_WORKBOOK_GLOBALS_4W`、`XL_WORKSHEET`、`XL_WRITEACCESS`、`XL_WSBOOL`、`XL_XF`、`XL_XF2`、`XL_XF3`、`XL_XF4`、`_brecstrg`、`_cell_opcode_dict`、`_cell_opcode_list`、`biff_rec_name_dict`、`biff_text_from_num`、`bofcodes`、`boflen`、`encoding_from_codepage`、`error_text_from_code`
- 类 `XLRDError`　
- 类 `BaseObject`　`dump`
  - 类属性　`_repr_these`

## book.py

- 模块函数　`open_workbook_xls`、`expand_cell_address`、`colname`、`display_cell_address`、`unpack_SST_table`
- 模块赋值　`DEBUG`、`MY_EOF`、`SUPPORTED_VERSIONS`、`_code_from_builtin_name`、`builtin_name_from_code`、`code_from_builtin_name`、`empty_cell`
- 类 `Name`　`cell`、`area2d`
  - 类属性　`_repr_these`、`binary`、`book`、`builtin`、`complex`、`func`、`funcgroup`、`hidden`、`macro`、`name`、`name_index`、`raw_formula`、`result`、`scope`、`vbasic`
- 类 `Book`　`sheets`、`sheet_by_index`、`__iter__`、`sheet_by_name`、`__getitem__`、`sheet_names`、`sheet_loaded`、`unload_sheet`、`release_resources`、`__enter__`、`__exit__`、`__init__`、`biff2_8_load`、`initialise_format_info`、`get2bytes`、`get_record_parts`、`get_record_parts_conditional`、`get_sheet`、`get_sheets`、`fake_globals_get_sheet`、`handle_boundsheet`、`handle_builtinfmtcount`、`derive_encoding`、`handle_codepage`、`handle_country`、`handle_datemode`、`handle_externname`、`handle_externsheet`、`handle_filepass`、`handle_name`、`names_epilogue`、`handle_obj`、`handle_supbook`、`handle_sheethdr`、`handle_sheetsoffset`、`handle_sst`、`handle_writeaccess`、`parse_globals`、`read`、`getbof`
  - 类属性　`biff_version`、`codepage`、`colour_map`、`countries`、`datemode`、`encoding`、`font_list`、`format_list`、`format_map`、`load_time_stage_1`、`load_time_stage_2`、`name_and_scope_map`、`name_map`、`name_obj_list`、`nsheets`、`palette_record`、`style_name_map`、`user_name`、`xf_list`

## compdoc.py

- 模块函数　`_build_family_tree`、`x_dump_line`、`dump_list`
- 模块赋值　`EOCSID`、`EVILSID`、`FREESID`、`MSATSID`、`SATSID`、`SIGNATURE`
- 类 `CompDocError`　
- 类 `DirNode`　`__init__`、`dump`
- 类 `CompDoc`　`__init__`、`_get_stream`、`_dir_search`、`get_named_stream`、`locate_named_stream`、`_locate_stream`

## formatting.py

- 模块函数　`initialise_colour_map`、`nearest_colour_index`、`handle_efont`、`handle_font`、`is_date_format_string`、`handle_format`、`handle_palette`、`palette_epilogue`、`handle_style`、`check_colour_indexes_in_obj`、`fill_in_standard_formats`、`handle_xf`、`xf_epilogue`、`initialise_book`
- 模块赋值　`DEBUG`、`_cellty_from_fmtty`、`built_in_style_names`、`date_char_dict`、`date_chars`、`default_palette`、`excel_default_palette_b2`、`excel_default_palette_b5`、`excel_default_palette_b8`、`fmt_bracketed_sub`、`fmt_code_ranges`、`non_date_formats`、`num_char_dict`、`skip_char_dict`、`std_format_code_types`、`std_format_strings`
- 类 `EqNeAttrs`　`__eq__`、`__ne__`
- 类 `Font`　
  - 类属性　`bold`、`character_set`、`colour_index`、`escapement`、`family`、`font_index`、`height`、`italic`、`name`、`outline`、`shadow`、`struck_out`、`underline_type`、`underlined`、`weight`
- 类 `Format`　`__init__`
  - 类属性　`format_key`、`format_str`、`type`
- 类 `XFBorder`　
  - 类属性　`bottom_colour_index`、`bottom_line_style`、`diag_colour_index`、`diag_down`、`diag_line_style`、`diag_up`、`left_colour_index`、`left_line_style`、`right_colour_index`、`right_line_style`、`top_colour_index`、`top_line_style`
- 类 `XFBackground`　
  - 类属性　`background_colour_index`、`fill_pattern`、`pattern_colour_index`
- 类 `XFAlignment`　
  - 类属性　`hor_align`、`indent_level`、`rotation`、`shrink_to_fit`、`text_direction`、`text_wrapped`、`vert_align`
- 类 `XFProtection`　
  - 类属性　`cell_locked`、`formula_hidden`
- 类 `XF`　
  - 类属性　`_alignment_flag`、`_background_flag`、`_border_flag`、`_font_flag`、`_format_flag`、`_protection_flag`、`alignment`、`background`、`border`、`font_index`、`format_key`、`is_style`、`parent_style_index`、`protection`、`xf_index`

## formula.py

- 模块函数　`do_box_funcs`、`adjust_cell_addr_biff8`、`adjust_cell_addr_biff_le7`、`get_cell_addr`、`get_cell_range_addr`、`get_externsheet_local_range`、`get_externsheet_local_range_b57`、`nop`、`_opr_pow`、`_opr_lt`、`_opr_le`、`_opr_eq`、`_opr_ge`、`_opr_gt`、`_opr_ne`、`num2strg`、`evaluate_name_formula`、`decompile_formula`、`dump_formula`、`rownamerel`、`colnamerel`、`cellname`、`cellnameabs`、`cellnamerel`、`colname`、`rangename2d`、`rangename2drel`、`rangename3d`、`rangename3drel`、`quotedsheetname`、`sheetrange`、`sheetrangerel`
- 模块赋值　`ALL_FMLA_TYPES`、`FMLA_TYPEDESCR_MAP`、`FMLA_TYPE_ARRAY`、`FMLA_TYPE_CELL`、`FMLA_TYPE_COND_FMT`、`FMLA_TYPE_DATA_VAL`、`FMLA_TYPE_NAME`、`FMLA_TYPE_SHARED`、`FUNC_RANK`、`LEAF_RANK`、`STACK_ALARM_LEVEL`、`STACK_PANIC_LEVEL`、`_TOKEN_NOT_ALLOWED`、`__all__`、`_arith_argdict`、`_cmp_argdict`、`_strg_argdict`、`binop_rules`、`error_opcodes`、`func_defs`、`listsep`、`oBOOL`、`oERR`、`oMSNG`、`oNUM`、`oREF`、`oREL`、`oSTRG`、`oUNK`、`okind_dict`、`onames`、`szdict`、`sztab0`、`sztab1`、`sztab2`、`sztab3`、`sztab4`、`tAdd`、`tAttrNames`、`tConcat`、`tDiv`、`tIsectFuncs`、`tMul`、`tPower`、`tRangeFuncs`、`tSub`、`unop_rules`
- 类 `FormulaError`　
- 类 `Operand`　`__init__`、`__repr__`
  - 类属性　`kind`、`text`、`value`
- 类 `Ref3D`　`__init__`、`__repr__`

## info.py

- 模块赋值　`__VERSION__`、`__version__`

## sheet.py

- 模块函数　`unpack_RK`
- 模块赋值　`DEBUG`、`OBJ_MSO_DEBUG`、`_USE_SLOTS`、`_WINDOW2_options`、`cellty_from_fmtty`、`ctype_text`、`empty_cell`
- 类 `Sheet`　`__init__`、`cell`、`cell_value`、`cell_type`、`cell_xf_index`、`row_len`、`row`、`__getitem__`、`get_rows`、`row_types`、`row_values`、`row_slice`、`col_slice`、`col_values`、`col_types`、`tidy_dimensions`、`put_cell_ragged`、`put_cell_unragged`、`read`、`string_record_contents`、`update_cooked_mag_factors`、`fixed_BIFF2_xfindex`、`insert_new_BIFF20_xf`、`fake_XF_from_BIFF20_cell_attr`、`req_fmt_info`、`computed_column_width`、`handle_hlink`、`handle_quicktip`、`handle_msodrawingetc`、`handle_obj`、`handle_note`、`handle_txo`、`handle_feat11`、`__repr__`
  - 类属性　`__iter__`、`book`、`cell_note_map`、`col`、`col_label_ranges`、`colinfo_map`、`default_additional_space_above`、`default_additional_space_below`、`default_row_height`、`default_row_height_mismatch`、`default_row_hidden`、`defcolwidth`、`gcw`、`has_pane_record`、`horizontal_page_breaks`、`horz_split_first_visible`、`horz_split_pos`、`hyperlink_list`、`hyperlink_map`、`merged_cells`、`name`、`ncols`、`nrows`、`rich_text_runlist_map`、`row_label_ranges`、`rowinfo_map`、`split_active_pane`、`standardwidth`、`vert_split_first_visible`、`vert_split_pos`、`vertical_page_breaks`、`visibility`
- 类 `MSODrawing`　
- 类 `MSObj`　
- 类 `MSTxo`　
- 类 `Note`　
  - 类属性　`author`、`col_hidden`、`colx`、`rich_text_runlist`、`row_hidden`、`rowx`、`show`、`text`
- 类 `Hyperlink`　
  - 类属性　`desc`、`fcolx`、`frowx`、`lcolx`、`lrowx`、`quicktip`、`target`、`textmark`、`type`、`url_or_path`
- 类 `Cell`　`__init__`、`__repr__`
  - 类属性　`__slots__`
- 类 `Colinfo`　
  - 类属性　`bit1_flag`、`collapsed`、`hidden`、`outline_level`、`width`、`xf_index`
- 类 `Rowinfo`　`__init__`、`__getstate__`、`__setstate__`

## timemachine.py

- 模块赋值　`python_version`

## xldate.py

- 模块函数　`xldate_as_tuple`、`xldate_as_datetime`、`_leap`、`xldate_from_date_tuple`、`xldate_from_time_tuple`、`xldate_from_datetime_tuple`
- 模块赋值　`_JDN_delta`、`_XLDAYS_TOO_LARGE`、`_days_in_month`、`epoch_1900`、`epoch_1900_minus_1`、`epoch_1904`
- 类 `XLDateError`　
- 类 `XLDateNegative`　
- 类 `XLDateAmbiguous`　
- 类 `XLDateTooLarge`　
- 类 `XLDateBadDatemode`　
- 类 `XLDateBadTuple`　

## 上游测试

- `test_biffh.py`　`test_hex_char_dump`
- `test_cell.py`　`test_empty_cell`、`test_string_cell`、`test_number_cell`、`test_calculated_cell`、`test_merged_cells`
- `test_formats.py`　`test_text_cells`、`test_date_cells`、`test_time_cells`、`test_percent_cells`、`test_currency_cells`、`test_get_from_merged_cell`、`test_ignore_diagram`
- `test_formulas.py`　`test_cell_B2`、`test_cell_B3`、`test_cell_B4`、`test_cell_B5`、`test_cell_B6`、`test_cell_B7`、`test_cell_B8`、`test_unaryop`、`test_attrsum`、`test_func`、`test_func_var_args`、`test_if`、`test_choose`、`test_evaluate_name_formula_with_invalid_operand`
- `test_ignore_workbook_corruption_error.py`　`test_not_corrupted`
- `test_inspect.py`　`test_xlsx`、`test_xlsb`、`test_ods`、`test_zip`、`test_xls`、`test_content`、`test_unknown`
- `test_missing_records.py`　`test_default_format`、`test_default_window2_options`
- `test_open_workbook.py`　`test_names_demo`、`test_ragged_rows_tidied_with_formatting`、`test_BYTES_X00`、`test_open_xlsx`、`test_open_unknown`
- `test_sheet.py`　`test_nrows`、`test_ncols`、`test_cell`、`test_cell_error`、`test_cell_type`、`test_cell_type_error`、`test_cell_value`、`test_cell_value_error`、`test_cell_xf_index`、`test_cell_xf_index_error`、`test_col`、`test_row`、`test_getitem_int`、`test_getitem_tuple`、`test_getitem_failure`、`test_get_rows`、`test_iter`、`test_col_slice`、`test_col_types`、`test_col_values`、`test_row_slice`、`test_row_types`、`test_row_values`、`test_read_ragged`
- `test_workbook.py`　`test_open_workbook`、`test_nsheets`、`test_sheet_by_name`、`test_sheet_by_index`、`test_sheets`、`test_sheet_names`、`test_getitem_ix`、`test_getitem_name`、`test_iter`
- `test_xldate.py`　`test_date_as_tuple`、`test_time_as_tuple`、`test_xldate_from_date_tuple`、`test_xldate_from_time_tuple`、`test_xldate_from_datetime_tuple`
- `test_xldate_to_datetime.py`　`test_dates_and_times_1900_epoch`、`test_dates_only_1900_epoch`、`test_dates_only_1904_epoch`、`test_times_only`
