// The newapi plugin's three pages, first in the sidebar under Sites:
// Overview, the signed-in site's account at a glance, Token management,
// its API tokens, each of which can be made a provider (a channel) of its
// own, and Usage logs, each request the site counted, as its own page
// shows them.
//
// magpie is signed in to one site at a time, and nothing else in the
// window can be used until it is (page.js's gate). This file registers the
// pages and their markup, before app.js; page.js, after app.js, is their
// code. Both are built as the Usage page is: a .usage-head with the
// period's segs and the refresh that turns while it reads, the account in
// a card, then tiles and lists that show skeletons while they load (and
// the loading bird on them). Every call to the site goes through magpie
// (internal/gui/newapi.go), which keeps the sign-in.
magpie.plugin("newapi", (ctx) => {
  const refresh = `
    <span class="usage-refresh">
      <button class="icon na-reload" type="button" aria-label="Refresh now" data-tt><svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2.5v3h-3"/></svg></button>
    </span>`;
  ctx.slots.add("page", {
    key: "site",
    title: "Overview",
    html: `
  <div class="usage-head na-head">
    <div class="segs" id="naDays"></div>
    <span class="grow"></span>${refresh}
  </div>
  <div class="list na-card" id="naWho"></div>
  <div class="na-body" id="naOverview"></div>`,
    open: () => window.naOpen?.("site"),
    relang: () => window.naDraw?.(),
  });
  ctx.slots.add("page", {
    key: "tokens",
    title: "Token management",
    html: `
  <div class="usage-head na-head">
    <input class="sess-filter na-q" id="naQ" type="search" spellcheck="false" autocomplete="off" placeholder="Search tokens" data-tp>
    <span class="grow"></span>${refresh}
    <button class="text primary na-new" id="naNew" type="button"><span data-t>New token</span></button>
  </div>
  <div class="list na-card" id="naWhoTokens"></div>
  <div class="na-body" id="naTokens"></div>`,
    open: () => window.naOpen?.("tokens"),
    relang: () => window.naDraw?.(),
  });
  ctx.slots.add("page", {
    key: "logs",
    title: "Usage logs",
    html: `
  <div class="usage-head na-head">
    <div class="segs" id="naLogRange"></div>
    <button class="sess-pick na-type" id="naLogType" type="button"></button>
    <span class="grow"></span>${refresh}
  </div>
  <div class="list na-card" id="naWhoLogs"></div>
  <div class="na-head na-filters">
    <input class="sess-filter" id="naLogToken" type="search" spellcheck="false" autocomplete="off" placeholder="Token name" data-tp>
    <input class="sess-filter" id="naLogModel" type="search" spellcheck="false" autocomplete="off" placeholder="Model name" data-tp>
    <input class="sess-filter" id="naLogGroup" type="search" spellcheck="false" autocomplete="off" placeholder="Group name" data-tp>
    <input class="sess-filter" id="naLogReq" type="search" spellcheck="false" autocomplete="off" placeholder="Request ID" data-tp>
  </div>
  <div class="na-body" id="naLogs"></div>`,
    open: () => window.naOpen?.("logs"),
    relang: () => window.naDraw?.(),
  });
});
