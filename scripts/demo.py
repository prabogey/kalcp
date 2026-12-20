"""Exercise the offline MCP server with an independent JSON-RPC client."""
import argparse
import json
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]


def run(raw):
    # Always launch the synthetic executable. It ignores Kalshi credentials.
    with subprocess.Popen(
        ["go", "run", "./examples/offline"], cwd=ROOT, stdin=subprocess.PIPE,
        stdout=subprocess.PIPE, text=True, encoding="utf-8"
    ) as server:
        def call(request_id, method, **params):
            message = dict(jsonrpc="2.0", method=method, params=params)
            if request_id is not None:
                message["id"] = request_id
            line = json.dumps(message, separators=(",", ":"))
            if raw:
                print(">", line, flush=True)
            print(line, file=server.stdin, flush=True)
            if request_id is None:
                return
            line = server.stdout.readline()
            if raw:
                print("<", line.rstrip(), flush=True)
            if not line:
                raise RuntimeError("Server stopped before replying")
            response = json.loads(line)
            if response.get("id") != request_id or "result" not in response:
                raise RuntimeError(f"Unexpected response to {method}: {response}")
            return response["result"]

        call(1, "initialize", protocolVersion="2025-11-25",
             capabilities={}, clientInfo=dict(name="kalcp-example", version="1"))
        call(None, "notifications/initialized")
        tools = call(2, "tools/list")["tools"]
        if [tool["name"] for tool in tools] != ["draft_buy_limit"]:
            raise RuntimeError("Expected exactly one draft tool")
        order = dict(tickers=["DEMO-RACE-RED"], side="yes", limit="0.16", quantity=12)
        cases = [
            (order, "READY for manual review", "$1.92"),
            (dict(order, tickers=["DEMO-FAIR-RAIN"], limit="0.425", all_in_cap="5.10"),
             "BLOCKED", "$5.10"),
        ]
        for i, (args, expected, premium) in enumerate(cases, 3):
            result = call(i, "tools/call", name=tools[0]["name"], arguments=args)
            ticket = result["content"][0]["text"]
            if not raw:
                print(ticket, end="\n\n")
            heading = "OFFLINE EXAMPLE\nDraft only. No order placed.\n" + expected
            if not ticket.startswith(heading) or f"premium before fees {premium}" not in ticket:
                raise RuntimeError(f"Unexpected example ticket for {args['tickers'][0]}")
        server.stdin.close()
        return server.wait(timeout=5)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--jsonrpc", action="store_true", help="print the raw transcript")
    sys.exit(run(parser.parse_args().jsonrpc))
