// Feed the real bundled resources and offline MCP results to an isolated host.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {chromium} = require("playwright-core");
const input = JSON.parse(fs.readFileSync(0, "utf8"));
const capture = process.env.KALCP_TEST_CAPTURE;

async function trial(browser) {
  const page = await browser.newPage();
  page.setDefaultTimeout(4000);
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.route("**/*", route => {
    if (route.request().url() === "https://host.test/") {
      return route.fulfill({contentType: "text/html", body:
        '<!doctype html><style>body{margin:0}iframe{border:0;width:100%;display:block}</style><iframe sandbox="allow-scripts"></iframe>'});
    }
    errors.push(route.request().url());
    return route.abort();
  });
  const cases = {
    get_quote: "quote", get_market: "market", get_orderbook: "book",
    search_markets: "search", draft_buy_limit: "ready",
  };
  const snapshots = [];
  for (const [tool, name] of Object.entries(cases)) {
    await page.setViewportSize({width: 640, height: 900});
    await page.goto("https://host.test/");
    await page.evaluate(({html, result}) => {
      const frame = document.querySelector("iframe");
      window.notify = (method, params) => frame.contentWindow.postMessage({jsonrpc:"2.0",method,params}, "*");
      window.received = [];
      window.onmessage = ({source, data}) => {
        if (source !== frame.contentWindow) return;
        window.received.push(data);
        switch (data.method) {
          case "ui/initialize":
            source.postMessage({jsonrpc:"2.0",id:data.id,result:{
              protocolVersion:"2026-01-26",hostCapabilities:{openLinks:{}},
              hostInfo:{name:"test",version:"1"},hostContext:{theme:"light"},
            }}, "*");
            break;
          case "ui/notifications/initialized":
            if (result) window.notify("ui/notifications/tool-result", result);
            break;
          case "ui/notifications/size-changed": frame.height = data.params.height; break;
        }
      };
      frame.srcdoc = html;
    }, {html: input.pages[tool], result: name === "quote" ? null : input[name]});
    const frame = page.frameLocator("iframe");
    const view = frame.locator("main");
    const send = response => page.evaluate(r => window.notify("ui/notifications/tool-result", r), response);
    if (name === "quote") {
      // Simulate a host delivering the result only after the view has loaded.
      await page.waitForFunction(() => window.received.some(m => m.method === "ui/notifications/initialized"));
      await frame.getByText("Waiting for the result…").waitFor();
      await send(input.quote);
    }
    await frame.locator("#offline").waitFor();
    await page.waitForFunction(() => Number(document.querySelector("iframe").height) > 180);
    const text = (await view.innerText()).replaceAll("\u00a0", " ");
    assert.equal(text.includes("undefined"), false);
    snapshots.push(name + "\n" + text.replace(/Retrieved [^\n]+ UTC/g, "Retrieved <time> UTC"));
    const messages = await page.evaluate(() => window.received);
    assert.equal(messages[0].params.protocolVersion, "2026-01-26");
    assert.equal(messages[1].method, "ui/notifications/initialized");
    const fit = async label => {
      const box = await view.evaluate(m => ({width:m.scrollWidth,viewport:innerWidth,height:m.offsetHeight}));
      assert(box.width <= box.viewport, label + " overflow");
      await page.waitForFunction(h => Number(document.querySelector("iframe").height) >= h, box.height);
      if (capture) await page.locator("iframe").screenshot({path: path.join(capture, label + ".png")});
    };
    await fit(name);
    await page.setViewportSize({width: 320, height: 900});
    await page.evaluate(() => window.notify("ui/notifications/host-context-changed", {theme:"dark"}));
    await frame.locator('html[style*="dark"]').waitFor({state:"attached"});
    await fit(name + "-narrow");
    if (name === "quote") {
      const malformed = structuredClone(input.quote);
      delete malformed.structuredContent.display;
      await send(malformed);
      const fallback = frame.locator("#result pre");
      await fallback.waitFor();
      assert.equal((await fallback.innerText()).replace(/\s+/g, " "), input.quote.content[0].text.replace(/\s+/g, " "));
      const empty = structuredClone(input.quote);
      delete empty.structuredContent.display.yes_ask;
      await send(empty);
      await frame.getByText("Unavailable", {exact:true}).waitFor();
      assert.doesNotMatch(await view.innerText(), /17¢|488/);
      const live = structuredClone(input.quote);
      live.structuredContent.exchange_updated_at = "2026-01-01T09:10:11.123Z";
      live.structuredContent.notice = "Prices may have changed.";
      await send(live);
      await frame.getByText(/Exchange update 2026-01-01 09:10:11\.123\sUTC/).waitFor();
      await send(input.failure);
      await frame.locator(".warning").waitFor();
      assert.doesNotMatch(await view.innerText(), /17¢|488/);
    } else if (name === "ready") {
      assert.match(await view.innerText(), /Estimated net profit\s+\$8\.2012\s+\$8\.20\s+Potential payout\s+\$10\.00/);
      await frame.getByText("Fee assumptions").press("Enter");
      await frame.getByText(/Assumes one taker fill/).waitFor();
      await send(input.no);
      await frame.getByText(/NO wins at \$1 per contract/).waitFor();
      assert.match(await view.innerText(), /Estimated net profit\s+\$0\.3011\s+\$0\.30\s+Potential payout\s+\$2\.00/);
      await fit("no");
      const loss = structuredClone(input.ready);
      loss.structuredContent.if_won.whole_cent_net_profit = "-0.01";
      await send(loss);
      await frame.getByText("-$0.01", {exact:true}).waitFor();
      await send(input.blocked);
      await frame.getByText("Blocked", {exact:true}).waitFor();
      assert.match(await view.innerText(), /exceeds all-in cap \$1.70/);
      assert.doesNotMatch(await view.innerText(), /Potential payout|net profit/);
      await fit("blocked");
      await send(input.unknown);
      await frame.getByText("Unknown", {exact:true}).first().waitFor();
      assert.equal(await frame.getByText("Unknown", {exact:true}).count(), 3);
      assert.match(await view.innerText(), /Estimated net profit\s+Unknown[\s\S]*Potential payout\s+\$4\.00/);
      assert.doesNotMatch(await view.innerText(), /Blocked|1\.7988/);
      await fit("unknown");
    } else if (name === "market") {
      await frame.getByText("Price bands (USD)", {exact:true}).click();
      await frame.getByText("0.0100", {exact:true}).waitFor();
      await fit("bands");
      const hostile = structuredClone(input.market);
      hostile.structuredContent.market.title = "<img src=x onerror=alert(1)>";
      hostile.structuredContent.market.rules_primary = "abc\u202Edef";
      hostile.structuredContent.event_url = "https://example.invalid";
      hostile.structuredContent.offline = false;
      await send(hostile);
      await frame.getByText(/<img src=x/).waitFor();
      assert.equal(await frame.locator("img,a,button").count(), 0);
      assert.match(await view.innerText(), /abcdef/);
      hostile.structuredContent.event_url = "https://kalshi.com/events/demo-race";
      await send(hostile);
      await frame.getByText("View event on Kalshi").click();
      await page.waitForFunction(() => window.received.some(m => m.method === "ui/open-link"));
      const request = await page.evaluate(() => window.received.find(m => m.method === "ui/open-link"));
      assert.deepEqual(request.params, {url:"https://kalshi.com/events/demo-race"});
      await page.evaluate(id => document.querySelector("iframe").contentWindow.postMessage(
        {jsonrpc:"2.0",id,result:{isError:true}}, "*"), request.id);
      await frame.getByText(request.params.url).waitFor();
    } else if (name === "search") {
      const ticker = frame.getByRole("button").first();
      await ticker.focus();
      await ticker.press("Enter");
      assert.equal(await ticker.evaluate(() => getSelection().toString()), "DEMO-RACE-BLUE");
      await send({structuredContent:{candidates:[],matches_found:0,events_scanned:12,partial:true}});
      await frame.getByText(/Partial search/).waitFor();
      assert.equal(await frame.getByRole("button").count(), 0);
    } else if (name === "book") {
      const bars = await frame.locator("td[style]").evaluateAll(cells => cells.map(c => c.style.getPropertyValue("--depth")));
      assert(bars.includes("100%") && bars.some(b => parseFloat(b) < 100));
      const one = structuredClone(input.book);
      Object.assign(one.structuredContent, {state:"one_sided",yes_asks:[],no_bids:[],spread_dollars:undefined});
      await send(one);
      await frame.getByText("No bids").waitFor();
      await send({structuredContent:{...one.structuredContent,state:"empty"}});
      await frame.getByText("No resting bids on either side.").waitFor();
      assert.equal(await frame.locator("table").count(), 0);
    }
    assert.equal(await page.evaluate(() => window.received.some(m =>
      ["tools/call", "ui/message", "ui/update-model-context"].includes(m.method))), false);
  }
  assert.deepEqual(errors, []);
  const text = snapshots.join("\n\n") + "\n";
  if (capture) fs.writeFileSync(path.join(capture, "cards.txt"), text);
  assert.equal(text, fs.readFileSync(path.join(__dirname, "cards.txt"), "utf8"));
}

(async () => {
  const browser = await chromium.launch({channel:"chrome", headless:true});
  try { await trial(browser); } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
