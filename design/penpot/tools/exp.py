#!/usr/bin/env python3
import sys, pathlib
sys.path.insert(0, str(pathlib.Path(__file__).parent))
from mcp import init, rpc
init()
r = rpc("tools/call", {"name":"export_shape","arguments":{"shapeId":sys.argv[1],"format":"png"}})
res = r.get("result", r)
for c in res.get("content", []):
    if c.get("type") == "image":
        import base64
        out = pathlib.Path(sys.argv[2] if len(sys.argv)>2 else "shot.png")
        out.write_bytes(base64.b64decode(c["data"]))
        print(f"saved {out} ({out.stat().st_size} bytes)")
    else:
        print(c.get("text","")[:400])
