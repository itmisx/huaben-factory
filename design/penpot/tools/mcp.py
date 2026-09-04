#!/usr/bin/env python3
"""极简 MCP over streamable-HTTP 客户端（驱动本地 penpot MCP server）。"""
import json, urllib.request

URL = "http://localhost:4401/mcp"
SESSION = {"id": None}

def rpc(method, params=None, notify=False):
    body = {"jsonrpc": "2.0", "method": method}
    if params is not None:
        body["params"] = params
    if not notify:
        rpc.n = getattr(rpc, "n", 0) + 1
        body["id"] = rpc.n
    hdr = {"Content-Type": "application/json",
           "Accept": "application/json, text/event-stream"}
    if SESSION["id"]:
        hdr["mcp-session-id"] = SESSION["id"]
    req = urllib.request.Request(URL, json.dumps(body).encode(), hdr)
    with urllib.request.urlopen(req, timeout=180) as r:
        sid = r.headers.get("mcp-session-id")
        if sid:
            SESSION["id"] = sid
        raw = r.read().decode()
    if notify or not raw.strip():
        return None
    for line in raw.splitlines():
        if line.startswith("data: "):
            return json.loads(line[6:])
    return json.loads(raw)

def init():
    r = rpc("initialize", {"protocolVersion": "2024-11-05", "capabilities": {},
                           "clientInfo": {"name": "claude-code", "version": "1.0"}})
    rpc("notifications/initialized", notify=True)
    return r

def call(name, args=None):
    r = rpc("tools/call", {"name": name, "arguments": args or {}})
    if "error" in r:
        return "ERROR: " + json.dumps(r["error"], ensure_ascii=False)
    out = []
    for c in r.get("result", {}).get("content", []):
        out.append(c.get("text", json.dumps(c)[:200]))
    return "\n".join(out)
