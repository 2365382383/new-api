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
const fixtureImage = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNQi+j8DwADtgIHIn7ArAAAAABJRU5ErkJggg==", "base64");
const fixtureTimestamp = Date.parse("2026-12-01T00:00:00.000Z");
const firstProject = { project_id: "first-project", revision: 1, title: "First project", created_at: fixtureTimestamp, updated_at: fixtureTimestamp };
const secondProject = { ...firstProject, project_id: "second-project", title: "Second project" };

let failNextAssetCatalogRead = true;
let currentScenario = "";
const assetStoreWrites = [];
const assetContentReads = new Set();
const canvasApiRequests = [];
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
  if (pathname === "/prompt-catalog/data/catalog.json") {
    canvasApiRequests.push("GET " + pathname);
    response.writeHead(200, { "Content-Type": "application/json" });
    response.end(JSON.stringify({ items: [{ id: "sample", title: "Fixture prompt", prompt: "A quiet garden" }] }));
    return;
  }
  if (decodedPath.startsWith("/api/")) {
    if (decodedPath.startsWith("/api/canvas/")) {
      canvasApiRequests.push(request.method + " " + decodedPath + url.search);
    }
    let data = [];
    if (decodedPath === "/api/canvas/state/app_state/infinite-canvas:asset_store") {
      if (request.method === "GET" && currentScenario === "asset-hydration-failure") {
        if (failNextAssetCatalogRead) {
          failNextAssetCatalogRead = false;
          response.writeHead(503, { "Content-Type": "application/json" });
          response.end(JSON.stringify({ success: false, message: "Temporary asset catalogue failure" }));
          return;
        }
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
      } else if (request.method === "GET") {
        data = null;
      }
      if (request.method === "PUT") {
        const saved = JSON.parse(requestBody);
        const state = JSON.parse(saved.value);
        assetStoreWrites.push(state.state.assets.map((asset) => asset.title));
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
      const isVideo = assetID.startsWith("video:");
      response.writeHead(200, { "Content-Type": isVideo ? "video/mp4" : "image/png" });
      response.end(isVideo ? Buffer.from("fixture-media") : fixtureImage);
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
    if (pathname === "/api/user/auth/logout") data = null;
    if (pathname === "/api/user/self") data = user;
    if (pathname === "/api/notice") data = "";
    if (pathname === "/api/canvas/bootstrap") data = { user_id: 1, models: [], groups: {} };
    if (pathname === "/api/canvas/projects" && request.method === "GET") {
      data = currentScenario === "page-loading"
        ? url.searchParams.get("offset") === "0" ? { items: [firstProject], next_offset: 100 } : { items: [secondProject], next_offset: -1 }
        : { items: [], next_offset: -1 };
    }
    if (decodedPath === "/api/canvas/projects/first-project" && request.method === "GET") {
      data = {
        project: firstProject,
        document: {
          id: firstProject.project_id, title: firstProject.title, nodes: [], connections: [], chatSessions: [], activeChatId: null,
          createdAt: new Date(fixtureTimestamp).toISOString(), updatedAt: new Date(fixtureTimestamp).toISOString(),
          backgroundMode: "lines", showImageInfo: false, viewport: { x: 12, y: 20, k: 1 },
        },
      };
    }
    if (
      decodedPath.startsWith("/api/canvas/state/") &&
      decodedPath !== "/api/canvas/state/app_state/infinite-canvas:asset_store"
    ) {
      data = { revision: 1 };
      if (request.method === "GET") {
        if (decodedPath === "/api/canvas/state/video_generation_logs") {
          data = ["First video result", "Second video result"].map((title, index) => ({
            key: "video-log-" + index,
            revision: 1,
            value: JSON.stringify({
              id: "video-log-" + index, title, prompt: "Fixture video " + index, createdAt: fixtureTimestamp - index,
              references: [{ id: "ref-" + index, name: "Fixture reference", type: "image/png", dataUrl: "", storageKey: "image:video-ref-" + index }],
              video: { id: "video-result-" + index, url: "", storageKey: "video:result-" + index, width: 128, height: 128, bytes: 256, mimeType: "video/mp4" },
            }),
          }));
        } else if (decodedPath === "/api/canvas/state/image_generation_logs") {
          data = [];
        } else {
          data = null;
        }
      }
    }
    response.writeHead(200, { "Content-Type": "application/json" });
    response.end(JSON.stringify({ success: true, data }));
    return;
  }
  if (
    request.method !== "GET" ||
    !(
      ["/", "/canvas", "/playground", "/logo.png", "/favicon.ico"].includes(pathname) ||
      pathname.startsWith("/static/") ||
      pathname.startsWith("/canvas-app/")
    )
  ) {
    response.writeHead(404).end();
    return;
  }
  try {
    const upstream = await fetch(new URL(pathname === "/playground" ? "/" : request.url, staticOrigin), {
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
    "page-loading",
    "keep-alive",
    "module-failure",
    "project-list-failure",
    "bootstrap-stall",
    "bootstrap-failure",
    "asset-hydration-failure",
  ]) {
    currentScenario = scenario;
    assetStoreWrites.length = 0;
    assetContentReads.clear();
    canvasApiRequests.length = 0;
    failNextAssetCatalogRead = true;
    const page = await browser.newPage({
      viewport: { width: 1440, height: 1000 },
      locale: "zh-CN",
    });
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    try {
      if (scenario === "bootstrap-stall" || scenario === "keep-alive") await page.clock.install();
      if (scenario === "project-list-failure") {
        await page.route(/\/api\/canvas\/projects\?offset=0$/, (route) => route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ success: false, message: "Fixture project list failure" }),
        }), { times: 1 });
      }
      if (scenario === "module-failure") {
        await page.route("**/canvas-app/assets/start-*.js", (route) => route.abort("failed"));
      }
      const startingRoute = scenario === "keep-alive" ? "playground" : "canvas";
      await page.goto(`${origin}/${startingRoute}`, { waitUntil: "domcontentloaded" });
      const frame = page.locator("iframe[title='无限画布']");
      const app = frame.contentFrame();
      const library = app.getByRole("heading", { name: "无限画布", exact: true });
      const videoWorkbench = app.getByRole("heading", { name: "视频创作台", exact: true });
      const imageWorkbench = app.getByRole("heading", { name: "生图工作台", exact: true });
      const openPage = (name) => app.getByRole("link", { name, exact: true }).click();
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
      } else if (scenario === "page-loading") {
        await app.getByRole("heading", { name: firstProject.title }).waitFor();
        assert.deepEqual(canvasApiRequests, ["GET /api/canvas/projects?offset=0"]);
        assert.equal(await frame.getAttribute("aria-busy"), "false");
        await app.getByRole("button", { name: "加载更多", exact: true }).click();
        await app.getByRole("heading", { name: secondProject.title }).waitFor();
        assert.deepEqual(canvasApiRequests, ["GET /api/canvas/projects?offset=0", "GET /api/canvas/projects?offset=100"]);

        await openPage("生图工作台");
        await imageWorkbench.waitFor();
        await app.getByText("暂无生成记录", { exact: true }).waitFor();
        assert.deepEqual(
          canvasApiRequests.slice(2).sort(),
          ["GET /api/canvas/bootstrap", "GET /api/canvas/state/app_state/canvas:preferences", "GET /api/canvas/state/image_generation_logs"].sort(),
        );

        const beforeVideo = canvasApiRequests.length;
        await openPage("视频创作台");
        await videoWorkbench.waitFor();
        await app.getByText("Second video result", { exact: true }).waitFor();
        assert.deepEqual(canvasApiRequests.slice(beforeVideo), ["GET /api/canvas/state/video_generation_logs"]);
        assert.equal(assetContentReads.size, 0);
        await app.getByText("First video result", { exact: true }).click();
        await app.locator("video[src^='blob:']").waitFor();
        assert.deepEqual([...assetContentReads].sort(), ["image:video-ref-0", "video:result-0"]);

        const projectRequest = page.waitForResponse("**/api/canvas/projects/first-project");
        await openPage("我的画布");
        await app.getByRole("heading", { name: firstProject.title }).click();
        assert.equal((await projectRequest).status(), 200);
        await app.getByText("First project", { exact: true }).waitFor();
        await openPage("提示词库");
        await app.getByText("Fixture prompt", { exact: true }).waitFor();
        assert.ok(canvasApiRequests.includes("GET /prompt-catalog/data/catalog.json"));
        assert.ok(canvasApiRequests.includes("GET /api/canvas/state/app_state/infinite-canvas:asset_store"));
      } else if (scenario === "keep-alive") {
        const playground = page.locator("a[href='/playground']").first();
        const canvasLink = page.locator("a[href='/canvas']").first();
        await canvasLink.waitFor();
        assert.equal(await frame.count(), 0);
        assert.deepEqual(canvasApiRequests, []);
        await canvasLink.click();
        await library.waitFor();
        await openPage("生图工作台");
        await imageWorkbench.waitFor();
        const input = app.getByRole("textbox").first();
        await input.fill("保留的草稿");
        await frame.evaluate((element) => element.dataset.keepAlive = "original");
        await playground.click();
        await page.waitForURL("**/playground");
        await frame.waitFor({ state: "hidden" });
        assert.equal(await frame.getAttribute("data-keep-alive"), "original");
        await page.clock.fastForward(29 * 60 * 1000);
        await canvasLink.click();
        await imageWorkbench.waitFor();
        assert.equal(await input.inputValue(), "保留的草稿");
        assert.equal(await frame.getAttribute("data-keep-alive"), "original");
        assert.equal(canvasApiRequests.filter((request) => request === "GET /api/canvas/bootstrap").length, 1);

        await playground.click();
        await page.waitForURL("**/playground");
        await frame.waitFor({ state: "hidden" });
        await page.clock.fastForward(30 * 60 * 1000);
        await frame.waitFor({ state: "detached" });
        await canvasLink.click();
        await library.waitFor();
        assert.equal(await frame.getAttribute("data-keep-alive"), null);
        await playground.click();
        await page.waitForURL("**/playground");
        await frame.waitFor({ state: "hidden" });
        await page.locator("header [data-slot='dropdown-menu-trigger']").last().click();
        await page.getByRole("menuitem", { name: "登出", exact: true }).click();
        await page.getByRole("button", { name: "登出", exact: true }).click();
        await page.waitForURL("**/sign-in");
        await frame.waitFor({ state: "detached" });
      } else if (scenario === "asset-hydration-failure") {
        await library.waitFor();
        assert.deepEqual(canvasApiRequests, ["GET /api/canvas/projects?offset=0"]);
        await openPage("我的资产");
        await app.getByText("无法读取资产目录，请重试", { exact: true }).waitFor();
        assert.deepEqual(assetStoreWrites, []);
        assert.equal(assetContentReads.size, 0);
        assert.equal(await frame.isVisible(), true);
        await app.getByRole("button", { name: /^重\s*试$/ }).click();
        await app.getByRole("heading", { name: "Restored image 0", exact: true }).waitFor();
        const firstImage = app.getByRole("img", { name: "Restored image 0", exact: true });
        await firstImage.waitFor();
        assert.ok(await firstImage.evaluate((image) => image.decode().then(() => image.naturalWidth > 0)));
        assert.equal(await app.getByRole("heading", { name: "Restored image 10", exact: true }).count(), 0);
        assert.deepEqual(assetStoreWrites, [], "reading the catalogue must not write it back");
        await app.getByText("视频", { exact: true }).click();
        await app.getByRole("heading", { name: "Restored video 0", exact: true }).waitFor();
        assert.equal([...assetContentReads].some((id) => id.startsWith("video:")), false);
        await app.getByRole("heading", { name: "Restored video 0", exact: true }).click();
        await app.locator("video[src^='blob:']").waitFor();
        assert.deepEqual([...assetContentReads].filter((id) => id.startsWith("video:")), ["video:fixture-0"]);
        assert.equal(assetContentReads.has("image:fixture-10"), false);

        await app.getByRole("button", { name: /^(关闭|Close)$/i }).click();
        await app.getByRole("button", { name: "新增资产", exact: true }).click();
        await app.getByPlaceholder("给资产起一个容易检索的名字").fill("New text asset");
        await app.getByPlaceholder("保存提示词、说明文案、参考描述等文本资产").fill("Fixture text");
        await app.getByRole("button", { name: /^保\s*存$/ }).click();
        await app.getByText("资产已保存", { exact: true }).waitFor();
        assert.deepEqual(assetStoreWrites, [["New text asset", ...restorationAssets.map((asset) => asset.title)]]);
      } else if (scenario === "module-failure") {
        await page.getByText("无法打开画布", { exact: true }).waitFor();
        assert.equal(await frame.isVisible(), false);
        await page.unrouteAll({ behavior: "ignoreErrors" });
        await page.getByRole("button", { name: "重试", exact: true }).click();
        await library.waitFor();
      } else if (scenario === "project-list-failure") {
        await app.getByText("无法读取画布，请重试", { exact: true }).waitFor();
        assert.equal(await app.getByRole("button", { name: "新建画布", exact: true }).isEnabled(), false);
        await app.getByRole("button", { name: /^重\s*试$/ }).click();
        await app.getByText("还没有画布", { exact: true }).waitFor();
        assert.deepEqual(canvasApiRequests, ["GET /api/canvas/projects?offset=0"]);
      } else {
        await library.waitFor();
        let unblock;
        let reached;
        const blockedRequest = new Promise((resolve) => { reached = resolve; });
        const hold = new Promise((resolve) => { unblock = resolve; });
        await page.route("**/api/canvas/bootstrap", async (route) => {
          reached();
          if (scenario === "bootstrap-stall") {
            await hold;
            return route.continue();
          }
          return route.fulfill({
            status: 503,
            contentType: "application/json",
            body: JSON.stringify({ success: false, message: "Fixture initialization failure" }),
          });
        });
        await openPage("生图工作台");
        await blockedRequest;
        if (scenario === "bootstrap-stall") {
          try {
            await page.clock.fastForward(60_000);
            assert.equal(await app.getByText("正在读取画布", { exact: true }).isVisible(), true);
            assert.equal(await page.getByText("无法打开画布", { exact: true }).count(), 0);
            assert.equal(await frame.getAttribute("aria-busy"), "false");
          } finally {
            unblock();
          }
        } else {
          await app.getByText("无法读取模型和参数配置，请重试", { exact: true }).waitFor();
          await page.unrouteAll({ behavior: "wait" });
          await app.getByRole("button", { name: /^重\s*试$/ }).click();
        }
        await imageWorkbench.waitFor();
        assert.equal(await frame.getAttribute("aria-busy"), "false");
      }
      assert.deepEqual(errors, [], `${scenario}: unexpected page errors`);
      console.log(`PASS ${scenario}`);
    } catch (error) {
      console.error(scenario, { canvasApiRequests, assetContentReads: [...assetContentReads], errors });
      throw error;
    } finally {
      await page.close();
    }
  }
} finally {
  await browser?.close();
  server.closeAllConnections();
  await new Promise((resolve) => server.close(resolve));
}
