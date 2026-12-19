"""Inventory xlrd source and upstream test definitions without running them."""
import argparse
import ast
from pathlib import Path
from zipfile import ZipFile

import xlrd

ROOT = Path(__file__).resolve().parents[1]
SOURCE = Path(xlrd.__file__).parent
TARGET = ROOT / "doc" / "upstream-inventory.md"


def functions(nodes):
    return [item.name for item in nodes if isinstance(item, ast.FunctionDef)]


def names(nodes):
    found = []
    for node in nodes:
        if isinstance(node, ast.Assign):
            found.extend(t.id for t in node.targets if isinstance(t, ast.Name))
    return sorted(set(found))


def symbols(items):
    return "、".join(f"`{name}`" for name in items)


def generate(archive):
    modules = sorted(SOURCE.glob("*.py"))
    declarations = []
    classes = methods = funcs = bindings = 0
    for module in modules:
        nodes = ast.parse(module.read_bytes()).body
        declarations.append(f"## {module.name}\n")
        for label, entries in [("模块函数", functions(nodes)), ("模块赋值", names(nodes))]:
            if entries:
                declarations.append(f"- {label}　{symbols(entries)}")
        funcs += len(functions(nodes))
        bindings += len(names(nodes))
        for cls in nodes:
            if not isinstance(cls, ast.ClassDef):
                continue
            classes += 1
            members = functions(cls.body)
            methods += len(members)
            declarations.append(f"- 类 `{cls.name}`　{symbols(members)}")
            if names(cls.body):
                declarations.append(f"  - 类属性　{symbols(names(cls.body))}")
        declarations.append("")
    tests = []
    cases = 0
    with ZipFile(archive) as z:
        for path in sorted(z.namelist()):
            if "/tests/test_" not in path or not path.endswith(".py"):
                continue
            methods_in_file = [n.name for n in ast.walk(ast.parse(z.read(path)))
                               if isinstance(n, ast.FunctionDef) and n.name.startswith("test_")]
            cases += len(methods_in_file)
            tests.append(f"- `{Path(path).name}`　{symbols(methods_in_file)}")
    header = [
        f"# xlrd {xlrd.__version__} 源码索引", "",
        "由 scripts/audit.py 生成。实现状态和验证依据见[移植清单](porting-status.md)。", "",
        f"共 {len(modules)} 个模块、{classes} 个顶层类、{funcs} 个模块函数、{methods} 个直接定义的方法、"
        f"{bindings} 个模块级简单赋值名称。上游 {len(tests)} 个测试文件包含 {cases} 个测试定义。", "",
        "统计仅覆盖静态声明，不展开运行时绑定、嵌套函数、条件分支和参数化实例。测试定义数量不等于通过数量。", "",
    ]
    TARGET.write_text("\n".join(header + declarations + ["## 上游测试", ""] + tests) + "\n",
                      encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("archive", type=Path, help="xlrd 2.0.2 source tag ZIP")
    args = parser.parse_args()
    if xlrd.__version__ != "2.0.2":
        raise SystemExit("Expected xlrd 2.0.2")
    generate(args.archive)
