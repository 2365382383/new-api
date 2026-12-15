import assert from "node:assert/strict";
import http from "node:http";
import { pathToFileURL } from "node:url";

// Serve production builds with isolated API fixtures. No live account,
// credentials, database, or generation is used. Only public static GETs reach
// the candidate container; every API request is answered by this fixture.
const staticOrigin = new URL(process.env.CANVAS_STATIC_ORIGIN);
const { chromium } = await import(pathToFileURL(process.env.CANVAS_PLAYWRIGHT_MODULE).href);
const user = {
  id: 1,
  username: "canvas-startup-fixture",
  role: 100,
  group: "default",
  setting: "{}",
};
const bundle = {
  access_token: "isolated-fixture-not-a-real-token",
  token_type: "Bearer",
  access_expires_at: 2000000000,
  user,
  session: {
    sid: "fixture-session",
    current: true,
    login_method: "password",
    ip: "127.0.0.1",
    user_agent: "fixture",
    created_at: 1,
    last_active_at: 1,
    expires_at: 2000000000,
  },
};
const restorationAssets = [
  ...Array.from({ length: 12 }, (_, index) => ({
    id: "restored-image-" + index,
    kind: "image",
    title: "Restored image " + index,
    coverUrl: "",
    tags: [],
    createdAt: "2026-12-01T00:00:00.000Z",
    updatedAt: "2026-12-01T00:00:00.000Z",
    data: {
      dataUrl: "",
      storageKey: "image:fixture-" + index,
      width: 128,
      height: 128,
      bytes: 256,
      mimeType: "image/png",
    },
  })),
  ...Array.from({ length: 2 }, (_, index) => ({
    id: "restored-video-" + index,
    kind: "video",
    title: "Restored video " + index,
    coverUrl: "",
    tags: [],
    createdAt: "2026-12-01T00:00:00.000Z",
    updatedAt: "2026-12-01T00:00:00.000Z",
    data: {
      url: "",
      storageKey: "video:fixture-" + index,
      width: 128,
      height: 128,
      bytes: 256,
      mimeType: "video/mp4",
    },
  })),
];
let failNextAssetContentRead = true;
let currentScenario = "";
const assetStoreWrites = [];
const assetContentReads = new Set();
const canvasApiRequests = [];
const assetSettingsResponses = [];
let legacyRedirects = false;
let legacyEntryRequests = 0;
const server = http.createServer(async (request, response) => {
  const url = new URL(request.url, "http://localhost");
  const pathname = url.pathname;
  const decodedPath = decodeURIComponent(pathname);
  let requestBody = "";
  if (request.method !== "GET" && request.method !== "HEAD") {
    for await (const chunk of request) requestBody += chunk;
  }
  if (pathname === "/canvas-app/index.html" && !url.search) legacyEntryRequests += 1;
  if (
    legacyRedirects &&
    !url.search &&
    ["/canvas-app", "/canvas-app/", "/canvas-app/index.html"].includes(pathname)
  ) {
    const headers = {
      Location: pathname === "/canvas-app" ? "/canvas-app/" : "/canvas-app",
    };
    if (pathname !== "/canvas-app/") headers["Cache-Control"] = "max-age=604800";
    if (pathname === "/canvas-app/index.html") {
      headers.Location = "./";
    }
    response.writeHead(301, headers).end();
    return;
  }
  if (pathname.startsWith("/api/") || pathname.startsWith("/api%2f")) {
    if (currentScenario === "asset-hydration-failure" && decodedPath.startsWith("/api/canvas/")) {
      canvasApiRequests.push(request.method + " " + decodedPath);
    }
    let data = [];
    if (decodedPath === "/api/canvas/state/app_state/infinite-canvas:asset_store") {
      if (request.method === "GET" && currentScenario === "asset-hydration-failure") {
        data = {
          key: "infinite-canvas:asset_store",
          revision: 1,
          value: JSON.stringify(
            JSON.stringify({
              state: { assets: restorationAssets },
              version: 0,
            }),
          ),
        };
        assetSettingsResponses.push({
          responseType: typeof data.value,
          valuePrefix: data.value.slice(0, 24),
          firstParseType: typeof JSON.parse(data.value),
          secondParseKeys: Object.keys(JSON.parse(JSON.parse(data.value))),
        });
      } else if (request.method === "GET") {
        data = null;
      }
      if (request.method === "PUT") {
        const saved = JSON.parse(requestBody);
        const state = JSON.parse(saved.value);
        assetStoreWrites.push(state.state.assets.length);
        data = { key: "infinite-canvas:asset_store", revision: 2 };
      }
    }
    if (
      decodedPath.startsWith("/api/canvas/assets/") &&
      decodedPath.endsWith("/content") &&
      request.method === "GET"
    ) {
      const assetID = decodedPath.split("/")[4];
      assetContentReads.add(assetID);
      if (
        currentScenario === "asset-hydration-failure" &&
        failNextAssetContentRead &&
        assetID === "image:fixture-0"
      ) {
        failNextAssetContentRead = false;
        response.writeHead(503, { "Content-Type": "application/json" });
        response.end(
          JSON.stringify({
            success: false,
            message: "Temporary asset read failure",
          }),
        );
        return;
      }
      response.writeHead(200, {
        "Content-Type": assetID.startsWith("video:") ? "video/mp4" : "image/png",
      });
      response.end(Buffer.from("fixture-media"));
      return;
    }
    if (pathname === "/api/status") {
      data = {
        system_name: "Canvas Startup Test",
        logo: "/logo.png",
        version: "startup-fixture",
      };
    }
    if (pathname === "/api/setup") data = { status: true };
    if (pathname === "/api/user/auth/refresh") data = bundle;
    if (pathname === "/api/user/self") data = user;
    if (pathname === "/api/notice") data = "";
    if (pathname === "/api/canvas/bootstrap") data = { user_id: 1, models: [], groups: {} };
    if (pathname === "/api/canvas/projects") data = { items: [], next_offset: -1 };
    if (
      decodedPath.startsWith("/api/canvas/state/") &&
      decodedPath !== "/api/canvas/state/app_state/infinite-canvas:asset_store"
    ) {
      data = request.method === "GET" ? null : { revision: 1 };
    }
    response.writeHead(200, { "Content-Type": "application/json" });
    response.end(JSON.stringify({ success: true, data }));
    return;
  }
  if (
    request.method !== "GET" ||
    !(
      ["/", "/canvas", "/logo.png", "/favicon.ico"].includes(pathname) ||
      pathname.startsWith("/static/") ||
      pathname.startsWith("/canvas-app/")
    )
  ) {
    response.writeHead(404).end();
    return;
  }
  try {
    const upstream = await fetch(new URL(request.url, staticOrigin), {
      headers: { "Accept-Encoding": "identity" },
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
    });
    const headers = Object.fromEntries(upstream.headers);
    for (const header of [
      "connection",
      "transfer-encoding",
      "content-encoding",
      "content-length",
    ]) {
      delete headers[header];
    }
    headers["cache-control"] = "no-store";
    response.writeHead(upstream.status, headers).end(Buffer.from(await upstream.arrayBuffer()));
  } catch {
    response.writeHead(502).end();
  }
});
await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  browser = await chromium.launch({
    executablePath: process.env.CANVAS_CHROMIUM_PATH,
    headless: true,
    args: ["--no-sandbox"],
  });
  for (const scenario of [
    "cached-redirect",
    "success",
    "module-failure",
    "bootstrap-stall",
    "bootstrap-failure",
    "asset-hydration-failure",
  ]) {
    currentScenario = scenario;
    if (scenario === "asset-hydration-failure") {
      assetStoreWrites.length = 0;
      assetContentReads.clear();
      canvasApiRequests.length = 0;
      assetSettingsResponses.length = 0;
      failNextAssetContentRead = true;
    }
    const page = await browser.newPage({
      viewport: { width: 1440, height: 1000 },
      locale: "zh-CN",
    });
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    try {
      if (scenario === "bootstrap-stall") await page.clock.install();
      const reachedBootstrap =
        scenario === "bootstrap-stall"
          ? page.waitForRequest("**/api/canvas/bootstrap", { timeout: 30_000 })
          : null;
      if (scenario === "module-failure") {
        await page.route("**/canvas-app/assets/start-*.js", (route) => route.abort("failed"));
      }
      if (scenario === "bootstrap-stall" || scenario === "bootstrap-failure") {
        await page.route("**/api/canvas/bootstrap", (route) => {
          if (scenario === "bootstrap-stall") return;
          return route.fulfill({
            status: 503,
            contentType: "application/json",
            body: JSON.stringify({
              success: false,
              message: "Fixture initialization failure",
            }),
          });
        });
      }
      await page.goto(`${origin}/canvas`, { waitUntil: "domcontentloaded" });
      const frame = page.locator("iframe[title='无限画布']");
      const library = page
        .frameLocator("iframe[title='无限画布']")
        .getByRole("heading", { name: "无限画布", exact: true });
      if (scenario === "cached-redirect") {
        await library.waitFor();
        legacyRedirects = true;
        const blank = page.waitForEvent("framenavigated", {
          predicate: (frame) => frame.url() === "about:blank",
        });
        await frame.evaluate((element) => {
          element.src = "about:blank";
        });
        await blank;
        const redirectFailure = page.waitForEvent("requestfailed", {
          predicate: (request) =>
            request.url().includes("/canvas-app/") && request.resourceType() === "document",
          timeout: 15_000,
        });
        await frame.evaluate((element) => {
          element.src = "/canvas-app/index.html#/canvas";
        });
        const failure = await redirectFailure;
        assert.equal(failure.failure()?.errorText, "net::ERR_TOO_MANY_REDIRECTS");
        assert.ok(legacyEntryRequests > 0, "legacy cache fixture was not requested");
        const beforeUpgrade = legacyEntryRequests;
        legacyRedirects = false;
        await page.reload({ waitUntil: "domcontentloaded" });
        try {
          await library.waitFor();
        } catch (error) {
          console.error("Upgrade cache evidence", {
            beforeUpgrade,
            afterUpgrade: legacyEntryRequests,
            frames: page.frames().map((frame) => frame.url()),
          });
          throw error;
        }
        assert.equal(
          legacyEntryRequests,
          beforeUpgrade,
          "browser must retain its legacy cache across the upgrade",
        );
        assert.equal(await frame.getAttribute("aria-busy"), "false");
      } else if (scenario === "success") {
        await library.waitFor();
        assert.equal(await frame.getAttribute("aria-busy"), "false");
      } else if (scenario === "asset-hydration-failure") {
        await page.getByText("无法打开画布", { exact: true }).waitFor();
        assert.equal(await frame.isVisible(), false);
        assert.deepEqual(
          assetStoreWrites,
          [],
          "failed asset hydration must not overwrite the saved list",
        );
        await page.unrouteAll({ behavior: "ignoreErrors" });
        await page.getByRole("button", { name: "重试", exact: true }).click();
        try {
          await library.waitFor();
        } catch (error) {
          console.error("Asset hydration retry evidence", {
            assetReads: [...assetContentReads],
            assetWrites: [...assetStoreWrites],
            apiRequests: [...canvasApiRequests],
            assetSettingsResponses: [...assetSettingsResponses],
            errors,
            frames: page.frames().map((frame) => frame.url()),
            frameBusy: await frame.getAttribute("aria-busy"),
            text: await page.locator("body").innerText(),
          });
          throw error;
        }
        assert.equal(await frame.getAttribute("aria-busy"), "false");
        assert.equal(assetContentReads.size, restorationAssets.length);
        assert.deepEqual(
          assetStoreWrites,
          [restorationAssets.length],
          "successful hydration must preserve all restored assets",
        );
      } else {
        if (scenario === "bootstrap-stall") {
          await reachedBootstrap;
          await page.clock.fastForward(60_000);
          assert.equal(await frame.getAttribute("aria-busy"), "true");
          assert.equal(await page.getByText("无法打开画布", { exact: true }).count(), 0);
        } else {
          await page.getByText("无法打开画布", { exact: true }).waitFor();
        }
        assert.equal(await frame.isVisible(), false);
        await page.unrouteAll({ behavior: "ignoreErrors" });
        await page.getByRole("button", { name: "重试", exact: true }).click();
        await library.waitFor();
        assert.equal(await frame.getAttribute("aria-busy"), "false");
      }
      assert.deepEqual(errors, [], `${scenario}: unexpected page errors`);
      console.log(`PASS ${scenario}`);
    } finally {
      await page.close();
    }
  }
} finally {
  await browser?.close();
  server.closeAllConnections();
  await new Promise((resolve) => server.close(resolve));
}
