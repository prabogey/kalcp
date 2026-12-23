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
        listing = call(2, "tools/list")
        tools = listing["tools"]
        expected = {"search_markets", "get_market", "get_quote", "get_orderbook", "draft_buy_limit"}
        if (listing.get("nextCursor") or len(tools) != len(expected)
                or {tool["name"] for tool in tools} != expected
                or not all(t["annotations"]["readOnlyHint"] for t in tools)):
            raise RuntimeError("Expected exactly five read-only tools")

        def tool(request_id, name, **args):
            result = call(request_id, "tools/call", name=name, arguments=args)
            text = result["content"][0]["text"]
            data = result["structuredContent"]
            if (result.get("isError") or len(result["content"]) != 1
                    or not text.startswith("OFFLINE EXAMPLE") or not data.get("offline")
                    or "kalshi.com/events" in json.dumps(result)):
                raise RuntimeError(f"Unexpected offline response for {name}")
            if name == "draft_buy_limit":
                if (f"Draft only. No order placed.\n{data['status'].upper()}" not in text
                        or f"premium before fees ${data['maximum_premium']}" not in text):
                    raise RuntimeError("Draft and structured terms disagree")
            elif "BLOCKED" in text or "Draft only" in text:
                raise RuntimeError(f"Unexpected draft for {name}")
            if not raw:
                print(text, end="\n\n")
            return data

        search = tool(3, "search_markets", query="Who wins the Red vs Blue relay?", purpose="browse")
        choices = {c["outcome"]: c["ticker"] for c in search["candidates"]}
        if choices != {"Red": "DEMO-RACE-RED", "Blue": "DEMO-RACE-BLUE"}:
            raise RuntimeError("Expected both relay teams")
        # The example user explicitly selects Red.
        ticker = choices["Red"]
        market = tool(4, "get_market", ticker=ticker)
        quote = tool(5, "get_quote", ticker=ticker)
        book = tool(6, "get_orderbook", ticker=ticker, depth=1)
        if (market["market"]["ticker"] != ticker or quote["ticker"] != ticker
                or quote["source"] != "snapshot" or quote["prices"]["yes_ask_dollars"] != "0.1700"
                or book["ticker"] != ticker or len(book["yes_asks"]) != 1
                or book["yes_asks"][0]["price_dollars"] != "0.1700"):
            raise RuntimeError("Unexpected relay contract or prices")

        order = dict(tickers=[ticker], side="yes", limit="0.16", quantity=12)
        ready = tool(7, "draft_buy_limit", **order)
        budget = tool(8, "draft_buy_limit", tickers=[ticker], side="yes", premium_budget="1.75")
        shares = tool(9, "draft_buy_limit", tickers=["DEMO-FAIR-RAIN"], side="yes", quantity=50)
        capped = tool(10, "draft_buy_limit", **dict(order, all_in_cap="1.92"))
        if (ready["status"] != "ready" or ready["maximum_premium"] != "1.92"
                or budget["status"] != "ready" or budget["quantity"] != 10
                or budget["limit"] != "0.17" or budget["unallocated_premium"] != "0.05"
                or budget["maximum_premium"] != "1.70" or "all_in_cap" in budget
                or shares["status"] != "ready" or shares["quantity"] != 50
                or shares["limit"] != "0.425" or shares["maximum_premium"] != "21.25"
                or not shares["fee"]["unknown_reason"]
                or capped["status"] != "blocked" or capped["all_in_cap"] != "1.92"
                or capped["maximum_premium"] != "1.92" or not capped["reason"]):
            raise RuntimeError("Unexpected manual ticket")
        server.stdin.close()
        return server.wait(timeout=5)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--jsonrpc", action="store_true", help="print the raw transcript")
    sys.exit(run(parser.parse_args().jsonrpc))
