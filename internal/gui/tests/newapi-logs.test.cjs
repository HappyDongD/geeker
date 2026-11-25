const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { fixture } = require("./fixtures/caller-keys.cjs");

// Sites › Usage logs: the signed-in New API site's own usage log, as its
// Usage logs page shows it. The filters reach magpie as the site reads
// them, each row says its cost in the site's currency, its tokens and its
// timing, and a row opens its details; in every language, in both
// engines, and at the tray panel's width with the table scrolling inside
// its card, not the page.
const words = {
  en: { page: "Usage logs", consume: "Consumption", details: "Log details" },
  zh: { page: "使用日志", consume: "消费", details: "日志详情" },
  "zh-TW": { page: "使用紀錄", consume: "消費", details: "紀錄詳情" },
  ja: { page: "使用ログ", consume: "消費", details: "ログの詳細" },
  de: { page: "Nutzungsprotokoll", consume: "Verbrauch", details: "Protokolldetails" },
};

const site = { id: "relay", name: "Fake Relay", url: "https://relay.test", signedIn: true, username: "dong" };
const status = { quota_per_unit: 500000, quota_display_type: "USD" };
const row = {
  id: 1, created_at: 1764000000, type: 2, token_name: "work", model_name: "gpt-5", quota: 1234,
  prompt_tokens: 1200, completion_tokens: 3000, use_time: 20, is_stream: true, group: "default",
  request_id: "req-abc123", other: JSON.stringify({ frt: 812, cache_tokens: 400, group_ratio: 1, model_ratio: 0.625, completion_ratio: 8 }),
};
const topup = { id: 2, created_at: 1764000100, type: 1, content: "Topped up $10", quota: 0, other: "" };

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of Object.keys(words)) {
    for (const width of [1100, 420]) {
      test(`${engine} ${lang} ${width}: Usage logs reads, filters and opens a row`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        t.after(() => browser.close());
        const page = await (await browser.newContext({ viewport: { width, height: 800 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(8000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [], asked = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", fixture(lang, "light", []));
        // the site itself has no logo here: the page falls back to its letter
        await page.route("https://relay.test/**", (route) => route.fulfill({ status: 404, body: "" }));
        // the site: signed in, its overview (for the currency) and its log
        await page.route("**/api/newapi**", async (route) => {
          const u = new URL(route.request().url()), json = (b) => route.fulfill({ contentType: "application/json", body: JSON.stringify(b) });
          if (u.pathname === "/api/newapi") return json({ sites: [site], current: site.id, presets: [] });
          const body = JSON.parse(route.request().postData() || "{}");
          if (u.pathname === "/api/newapi/overview") return json({ site, status, user: { quota: 0 }, today: {}, days: [], models: [], tokens: 0 });
          if (u.pathname === "/api/newapi/logs") {
            asked.push(body.log);
            return json({ page: 1, page_size: 50, total: 2, items: [row, topup], stat: { quota: 5000, refund_quota: 0, rpm: 3, tpm: 900 } });
          }
          return json({});
        });
        await page.goto("http://magpie.test/");
        // the sidebar's button where it shows; at the panel's width, the page itself
        const nav = page.locator('#nav button[data-view="logs"]');
        if (await nav.isVisible()) await nav.click();
        else await page.evaluate(() => show("logs"));
        const view = page.locator("#naLogs");
        await view.locator("table.na-logs tbody tr").first().waitFor();
        // the first read: today, every type, the site's first page
        assert.equal(asked[0].type, 0);
        assert.equal(asked[0].page, 1);
        assert.ok(asked[0].start > 0 && asked[0].end > asked[0].start, JSON.stringify(asked[0]));
        const first = view.locator("tbody tr").first();
        const text = await first.textContent();
        for (const want of ["gpt-5", "work", "$0.002468", "1,200 / 3,000", "150 t/s"]) assert.ok(text.includes(want), `${want} in ${text}`);
        assert.ok(text.includes(words[lang].consume), `type in ${text}`);
        // a top-up says the site's own words across the row
        assert.ok((await view.locator("tbody tr").nth(1).textContent()).includes("Topped up $10"));
        // the stat over the table
        assert.ok((await view.locator(".na-stats").textContent()).includes("$0.01"));

        // a token filter, read on Enter
        const tok = page.locator("#naLogToken");
        await tok.fill("work");
        await tok.press("Enter");
        await waitFor(() => asked.some((q) => q.token_name === "work"));
        // a type picked
        await page.locator("#naLogType").click();
        await page.locator(".proto-menu").getByText(words[lang].consume, { exact: true }).first().click();
        await waitFor(() => asked.some((q) => q.type === 2 && q.token_name === "work"));

        // a row opens its details, with its request ID
        await view.locator("tbody tr").first().click();
        const sheet = page.locator(".na-log-sheet");
        await sheet.waitFor();
        assert.ok((await sheet.textContent()).includes(words[lang].details));
        assert.ok((await sheet.textContent()).includes("req-abc123"));
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "the page wider than the window");
        assert.deepEqual(errors, []);
      });
    }
  }
}

async function waitFor(ok, ms = 8000) {
  const end = Date.now() + ms;
  while (!ok()) {
    if (Date.now() > end) throw new Error("timed out waiting");
    await new Promise((r) => setTimeout(r, 20));
  }
}
