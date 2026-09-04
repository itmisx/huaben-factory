#!/usr/bin/env python3
import sys, pathlib
sys.path.insert(0, str(pathlib.Path(__file__).parent))
from mcp import init, call
init()
code = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
print(call("execute_code", {"code": code}))
