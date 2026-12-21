// Optional local test only. Never navigate to Kalshi or touch the OS clipboard.
const {chromium} = require("playwright-core");
const assert = require("node:assert/strict");
const path = require("node:path");

async function trial(browser) {
  const url = new URL(process.argv[2]);
  assert.equal(url.hostname, "127.0.0.1");
  const context = await browser.newContext({viewport: {width: 1120, height: 900}});
  const page = await context.newPage();
  const logs = [];
  page.on("console", message => logs.push(message.text()));
  page.on("pageerror", error => logs.push(error.message));
  await context.route("**/*", route => {
    logs.push(route.request().url());
    return route.request().url() === url.href ? route.continue() : route.abort();
  });
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {value: {writeText: text => window.copied = text}});
  });
  const capture = async name => {
    const dir = process.env.KALCP_TEST_CAPTURE;
    if (dir) await page.screenshot({path: path.join(dir, name + ".png"), fullPage: name !== "narrow"});
  };
  await page.goto(url.href);
  await page.waitForSelector("#keyID:enabled");
  await capture("desktop");
  await page.setViewportSize({width: 375, height: 920});
  assert(await page.evaluate(() => document.body.scrollWidth <= innerWidth));
  await capture("narrow");
  await page.setViewportSize({width: 1120, height: 900});
  const link = page.getByRole("link", {name: "Open Kalshi API Keys"});
  assert.equal(await link.getAttribute("href"), "https://kalshi.com/account/profile");
  await page.getByRole("button", {name: "Copy public key"}).click();
  const pem = await page.textContent("#pem");
  assert.equal(await page.evaluate(() => window.copied), pem);
  assert.match(pem, /^-----BEGIN PUBLIC KEY-----\n[A-Za-z0-9+/=]+\n-----END PUBLIC KEY-----\n$/);
  const input = page.getByLabel("API Key ID", {exact: true});
  assert.equal(await input.getAttribute("type"), "password");
  await page.click("#verify");
  await page.waitForSelector("#keyID[aria-invalid=true]");
  await input.fill("fixture-EXCESS-marker");
  await input.press("Enter");
  await page.waitForSelector("text=Checking permissions");
  await page.waitForSelector("#error:has-text('Read alone')");
  assert.equal(await input.inputValue(), "");
  await capture("error");
  await input.fill("fixture-PRIVATE-marker");
  await page.click("#verify");
  await page.waitForSelector("text=Kalshi connected successfully");
  assert(!logs.join("").includes("fixture-"), "credential in browser output");
  await capture("connected");
  await page.click("#done");
}

(async () => {
  const browser = await chromium.launch({channel: "chrome", headless: true});
  try { await trial(browser); } finally { await browser.close(); }
})().catch(error => { console.error(error.message); process.exitCode = 1; });
