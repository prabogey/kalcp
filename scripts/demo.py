"""Independent line-oriented MCP client. Only Python's standard library is needed."""
import json
import subprocess
import sys


def call(request_id, method, **params):
    message = dict(jsonrpc="2.0", method=method, params=params)
    if request_id:
        message["id"] = request_id
    line = json.dumps(message, separators=(",", ":"))
    print(">", line, flush=True)
    print(line, file=proc.stdin, flush=True)
    if request_id:
        line = proc.stdout.readline()
        print("<", line.rstrip(), flush=True)
        response = json.loads(line)
        assert response["id"] == request_id and "result" in response
        return response["result"]


with subprocess.Popen([sys.argv[1]], stdin=subprocess.PIPE,
                      stdout=subprocess.PIPE, text=True) as proc:
    call(1, "initialize", protocolVersion="2025-11-25",
         capabilities={}, clientInfo=dict(name="raw", version="1"))
    call(None, "notifications/initialized")
    tools = call(2, "tools/list")["tools"]
    assert [tool["name"] for tool in tools] == ["draft_buy_limit"]
    prompts = call(3, "prompts/list")["prompts"]
    assert [p["name"] for p in prompts] == ["setup"] and not prompts[0].get("arguments")
    setup = call(4, "prompts/get", name="setup")["messages"]
    assert "KALSHI_API_KEY_ID" in setup[0]["content"]["text"]
    order = dict(tickers=["KXPRESPERSON-28-JOSS"], side="yes", limit="0.16", quantity=12)
    for i, (args, expected) in enumerate([
        (order, "READY for manual review"),
        (dict(order, all_in_cap="1.92"), "BLOCKED"),
    ], 5):
        result = call(i, "tools/call", name=tools[0]["name"], arguments=args)
        ticket = result["content"][0]["text"]
        assert ticket.startswith("Draft only. No order placed.\n" + expected)
        assert "Maximum premium before fees $1.92" in ticket
    proc.stdin.close()
    assert proc.wait(timeout=5) == 0
