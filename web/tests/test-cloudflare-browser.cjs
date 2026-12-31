"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const http = require("node:http");
const { execFileSync } = require("node:child_process");
const { chromium } = require("playwright");
const root = path.resolve(__dirname, "../..");
const output = path.join(root, "out", `cloudflare-smoke-${process.pid}-${Date.now()}`);
let manifest;
const requests = [];
const types = { ".wasm": "application/wasm", ".js": "application/javascript",
  ".json": "application/json", ".html": "text/html", ".wav": "audio/wav",
  ".css": "text/css", ".png": "image/png", ".md": "text/plain" };

function staticServer(directory, assetServer) {
  return http.createServer((request, response) => {
    let relative = decodeURIComponent(new URL(request.url, "http://localhost").pathname).slice(1);
    if (assetServer) {
      const prefix = manifest.r2_prefix + "/";
      if (!relative.startsWith(prefix)) { response.writeHead(404); response.end(); return; }
      relative = relative.slice(prefix.length);
      requests.push(relative);
      response.setHeader("Access-Control-Allow-Origin", "*");
      response.setHeader("Cache-Control", "public, max-age=31536000, immutable");
    } else {
      // サイト（utautts.yh.contact）のFunctionと同じく、エディタのHTMLとホスト側のJSをR2の荷物から返す。
      const app = "app/" + manifest.channel + "/" + manifest.deployment_id + "/";
      if (relative === manifest.editor) relative = "editor.html";
      else if (relative.startsWith(app)) relative = "app/" + relative.slice(app.length);
      else { response.writeHead(404); response.end(); return; }
    }
    const file = path.resolve(directory, relative);
    if (!file.startsWith(directory + path.sep)) { response.writeHead(400); response.end(); return; }
    fs.stat(file, (error, stat) => {
      if (error || !stat.isFile()) { response.writeHead(404); response.end(); return; }
      response.setHeader("Content-Type", types[path.extname(file)] || "application/octet-stream");
      response.setHeader("Content-Length", stat.size);
      if (request.method === "HEAD") { response.end(); return; }
      fs.createReadStream(file).pipe(response);
    });
  });
}

async function listen(server) {
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  return "http://127.0.0.1:" + server.address().port;
}

async function capturePhone(browser, editorURL) {
  const context = await browser.newContext({ locale: "ja-JP", viewport: { width: 390, height: 844 },
    deviceScaleFactor: 3, isMobile: true, hasTouch: true });
  const page = await context.newPage();
  try {
    await page.goto(editorURL);
    await page.waitForSelector("#loading.hidden", { state: "attached", timeout: 180000 });
    await page.waitForFunction(() => window.utauttsQtModule && window.utauttsQtModule._utauttsCallCompleted);
    await page.waitForTimeout(1500);
    await page.screenshot({ path: path.join(output, "phone-start.png") });
    await completeOnboarding(page, true);
    // LINE Seed JPに無い文字（ハングル、簡体字、ピンインの声調）が出ることを写しで確かめる。
    await page.evaluate(value => {
      window.utauttsMountFile("/tmp/utautts-open-project.utautts", new TextEncoder().encode(JSON.stringify(value)));
      window.utauttsQtModule._utauttsProjectFilePicked();
    }, { format: "utautts-project", format_version: 5, selected_index: 0, utterances: [
      { text: "한국어 텍스트입니다", language: "ja" },
      { text: "简体字：为习仅仓优值关 nǐ hǎo", language: "ja" },
      { text: "日本語の文章です。", language: "ja" },
    ] });
    await page.waitForTimeout(2500);
    await page.screenshot({ path: path.join(output, "phone-main.png") });
    const session = await context.newCDPSession(page);
    await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x: 32, y: 26 }] });
    await page.waitForTimeout(250);
    await page.screenshot({ path: path.join(output, "phone-header-pressed.png") });
    await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    await page.waitForTimeout(700);
    await page.screenshot({ path: path.join(output, "phone-menu.png") });
    console.log("Phone layout:", await page.locator("#screen").getAttribute("data-layout"),
      "dpr", await page.evaluate(() => window.devicePixelRatio));
  } catch (error) {
    console.error("phone capture failed:", error);
  } finally {
    await context.close();
  }
}

async function installTestCalls(page) {
  await page.evaluate(() => {
    const pending = new Map();
    let serial = 1000000;
    window.utauttsTestWorker.addEventListener("message", event => {
      const data = event.data;
      if (data.type !== "callResult") return;
      const callback = pending.get(data.id);
      if (!callback) return;
      pending.delete(data.id);
      callback(data.response);
    });
    window.utauttsTestCall = (method, request) => new Promise((resolve, reject) => {
      const id = ++serial;
      const timer = setTimeout(() => {
        pending.delete(id);
        reject(new Error(method + " timed out; engine status: " + window.utauttsEngineStatus));
      }, 120000);
      pending.set(id, result => { clearTimeout(timer); resolve(result); });
      window.utauttsCallAsync(method, JSON.stringify(request || {}), id);
    });
  });
}

async function completeOnboarding(page, mobile) {
  if (mobile) {
    await page.mouse.click(60, page.viewportSize().height - 34);
  } else {
    const box = await page.locator("#qt-shadow-container .qt-window", { hasText: "UtauTTSへようこそ" }).boundingBox();
    await page.mouse.click(box.x + box.width - 56, box.y + box.height - 28);
    await page.waitForTimeout(200);
    await page.mouse.click(500, 300);
  }
  await page.waitForTimeout(500);
}

async function closeStartupWindow(page) {
  const framelessClosePoints = await page.locator("#qt-shadow-container .qt-window").evaluateAll(windows => {
    const points = [];
    for (const window of windows) {
      if (/(^| - )UtauTTS$/.test(window.querySelector(".window-name")?.textContent || "")) continue;
      if (getComputedStyle(window).display === "none") continue;
      if (window.classList.contains("frameless")) {
        const rect = window.getBoundingClientRect();
        if (rect.width > 0 && rect.height > 0) points.push({ x: rect.right - 23, y: rect.top + 18 });
        continue;
      }
      const buttons = window.querySelectorAll(".title-bar .action-button");
      buttons[buttons.length - 1]?.click();
    }
    return points;
  });
  for (const point of framelessClosePoints) {
    await page.mouse.click(point.x, point.y);
    await page.waitForTimeout(200);
  }
}

async function expectMobileLayout(page, mobile) {
  try {
    await page.waitForSelector('#screen[data-layout="' + (mobile ? "mobile" : "desktop") + '"]');
  } catch (error) {
    console.error("layout marker:", await page.locator("#screen").getAttribute("data-layout"));
    await page.screenshot({ path: path.join(output, "layout-failure.png") });
    throw error;
  }
}

async function projectSnapshot(page) {
  await closeStartupWindow(page);
  await page.evaluate(() => {
    const shadow = document.querySelector("#qt-shadow-container").shadowRoot;
    const main = Array.from(shadow.querySelectorAll(".qt-window"))
      .find(value => /(^| - )UtauTTS$/.test(value.querySelector(".window-name")?.textContent || ""));
    main.querySelector("canvas").focus();
  });
  const download = page.waitForEvent("download", { timeout: 30000 });
  await page.keyboard.press("Control+s");
  await page.waitForTimeout(400);
  await page.keyboard.press("Enter");
  const stream = await (await download).createReadStream();
  const chunks = [];
  for await (const chunk of stream) chunks.push(chunk);
  return JSON.parse(Buffer.concat(chunks).toString("utf8"));
}

let menuShots = 0;
async function openMobileMenu(page, edge) {
  await page.mouse.click(26, 24);
  await page.waitForTimeout(250);
  await page.mouse.move(150, 420);
  await page.mouse.wheel(0, edge === "bottom" ? 3000 : -3000);
  await page.waitForTimeout(1000);
  await page.screenshot({ path: path.join(output, "mobile-menu-" + edge + "-" + (++menuShots) + ".png") });
}

async function checkMobilePagesAndDrag(page) {
  await page.setViewportSize({ width: 390, height: 844 });
  await expectMobileLayout(page, true);
  await openMobileMenu(page, "top");
  await page.mouse.click(140, 766);
  await page.waitForTimeout(250);
  await page.screenshot({ path: path.join(output, "mobile-settings-insets.png") });
  await page.mouse.click(364, 24);
  await openMobileMenu(page, "top");
  await page.mouse.click(140, 810);
  await page.waitForTimeout(250);
  await page.screenshot({ path: path.join(output, "mobile-dictionary-open.png") });
  await page.mouse.click(103, 706);
  await page.waitForTimeout(100);
  await page.screenshot({ path: path.join(output, "mobile-dictionary-insets.png") });
  await page.mouse.click(364, 24);
  await openMobileMenu(page, "bottom");
  await page.mouse.click(140, 718);
  await page.waitForTimeout(250);
  await page.screenshot({ path: path.join(output, "mobile-license.png") });
  const sourceURL = await page.locator("#source").getAttribute("href");
  await page.context().route("https://github.com/**", route => route.fulfill({ body: "source" }));
  const [sourcePage] = await Promise.all([
    page.context().waitForEvent("page", { timeout: 5000 }),
    page.mouse.click(335, 819),
  ]);
  await sourcePage.waitForURL(sourceURL, { timeout: 5000 });
  await sourcePage.close();
  await page.context().unroute("https://github.com/**");
  await page.mouse.click(364, 24);
  const before = await projectSnapshot(page);
  const session = await page.context().newCDPSession(page);
  await session.send("Input.dispatchTouchEvent", {
    type: "touchStart", touchPoints: [{ x: 30, y: 80 }],
  });
  for (const y of [90, 100, 110, 120, 130]) {
    await session.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x: 30, y }] });
    await page.waitForTimeout(40);
  }
  await session.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  await session.detach();
  const after = await projectSnapshot(page);
  assert.deepEqual(after.utterances.map(row => row.text), before.utterances.map(row => row.text).reverse(),
    "mobile touch drag must reorder utterances through their voicebank images");
  await page.screenshot({ path: path.join(output, "mobile-scrollbar-position.png") });
  console.log("Mobile touch-only reordering verified");
  await checkMobileSaveAll(page);
}

async function checkMobileSaveAll(page) {
  const downloads = [];
  page.on("download", download => downloads.push(download.suggestedFilename()));
  await openMobileMenu(page, "top");
  await page.mouse.click(140, 299);
  for (let i = 0; i < 360 && downloads.length < 1; ++i) await page.waitForTimeout(500);
  if (downloads.length < 1) {
    console.error("save-all trace:", await page.evaluate(() => window.utauttsCallTrace));
    await page.screenshot({ path: path.join(output, "mobile-save-all-failure.png") });
  }
  assert.equal(downloads.length, 1, "save all must analyze text first and download one ZIP");
  assert.ok(downloads[0].endsWith(".zip"), "save all must produce a ZIP file");
  console.log("Mobile save-all-WAV analyzed text and downloaded:", downloads.join(", "));
  await checkMobilePlayAll(page);
}

async function checkMobilePlayAll(page) {
  const before = await page.evaluate(() => (window.utauttsPlaybackEnds || []).length);
  await openMobileMenu(page, "top");
  await page.mouse.click(156, 484);
  try {
    await page.waitForFunction(count => (window.utauttsPlaybackEnds || []).length >= count + 2, before, { timeout: 120000 });
  } catch (error) {
    console.error("play-all ends:", await page.evaluate(() => window.utauttsPlaybackEnds));
    await page.screenshot({ path: path.join(output, "mobile-play-all-failure.png") });
    throw error;
  }
  const ends = await page.evaluate(count => window.utauttsPlaybackEnds.slice(count), before);
  assert.ok(ends.every(ratio => ratio > 0.95), "play all must play every utterance to its end: " + ends.join(", "));
  console.log("Mobile play-all played", ends.length, "utterances to the end");
}

async function checkResponsiveState(page) {
  await installTestCalls(page);
  const voices = await page.evaluate(() => window.utauttsTestCall("voicebanks"));
  assert.ok(voices.ok && voices.result.voicebanks.length);
  const english = await page.evaluate(voicebank_id => window.utauttsTestCall("synthesize",
    { text: "Hello, how are you today?", language: "en", voicebank_id, output_path: "/tmp/english.wav" }), voices.result.voicebanks[0].id);
  assert.ok(english.ok, english.error);
  assert.ok(!(english.result.logs || []).some(line => line.includes("音源の声に合わせました")), "the bundled voice adaptation must be used");
  const utterance = {
    text: "こんにちは。", language: "ja", phonemizer: "ja-kana",
    voicebank_id: voices.result.voicebanks[0].id, model_id: "none",
    alias_policy: "cv-only", tone: "D4", color: "", mora_duration_ms: 120, pause_duration_ms: 180,
    intonation: 1.4, apply_pitch: true,
    pitch_points: [75, -40, 20, 0, 0, 0], pitch_frames: [40, -60, 15],
    mora_durations_ms: [120, 130, 110, 140, 150, 180],
    mora_positions_ms: [0, 120, 250, 360, 500, 650],
    manual_pitch_edited: true, manual_mora_duration_edited: true,
    phoneme_overrides: [{ unit_index: 2, pitch_factor: 1.7, resampler_volume: 80 }],
  };
  const project = { format: "utautts-project", format_version: 5, selected_index: 1,
    utterances: [{ ...utterance, text: "最初の発話です。" }, utterance] };
  await page.evaluate(value => {
    window.utauttsMountFile("/tmp/utautts-open-project.utautts", new TextEncoder().encode(JSON.stringify(value)));
    window.utauttsQtModule._utauttsProjectFilePicked();
    const shadow = document.querySelector("#qt-shadow-container").shadowRoot;
    window.utauttsOriginalCanvas = Array.from(shadow.querySelectorAll(".qt-window"))
      .find(value => /(^| - )UtauTTS$/.test(value.querySelector(".window-name")?.textContent || "")).querySelector("canvas");
  }, project);
  await page.evaluate(() => window.utauttsTestCall("models"));
  await page.waitForFunction(() => window.utauttsCallTrace.some(call =>
    call.method === "predictProsody" && call.ok && call.reading), null, { timeout: 120000 });
  const before = await projectSnapshot(page);
  assert.equal(before.utterances.length, 2);
  assert.equal(before.selected_index, 1);
  assert.ok(before.utterances[1].analysis_cache.reading, "selected utterance must be analyzed before playback");
  assert.deepEqual(before.utterances[1].phoneme_overrides, utterance.phoneme_overrides);
  const fields = ["text", "language", "phonemizer", "voicebank_id", "model_id", "tone",
    "intonation", "alias_policy", "pitch_points", "pitch_frames", "mora_durations_ms", "mora_positions_ms",
    "manual_pitch_edited", "manual_mora_duration_edited", "phoneme_overrides"];
  function editable(value) {
    return { selected_index: value.selected_index,
      utterances: value.utterances.map(row => Object.fromEntries(fields.map(key => [key, row[key]]))) };
  }
  for (const width of [767, 768, 390, 1024]) {
    await page.setViewportSize({ width, height: 844 });
    await expectMobileLayout(page, width < 768);
    const after = await projectSnapshot(page);
    assert.deepEqual(editable(after), editable(before), "resize must preserve utterances and manual edits at " + width);
    assert.equal(await page.evaluate(() => window.utauttsOriginalCanvas.isConnected), true);
    assert.equal(await page.evaluate(() => window.utauttsTestWorkerCount), 1);
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expectMobileLayout(page, true);
  await page.mouse.click(362, 141);
  await page.waitForTimeout(250);
  await page.screenshot({ path: path.join(output, "responsive-sheet.png") });
  await page.setViewportSize({ width: 1024, height: 844 });
  await expectMobileLayout(page, false);
  assert.deepEqual(editable(await projectSnapshot(page)), editable(before));
  await page.setViewportSize({ width: 390, height: 844 });
  await expectMobileLayout(page, true);
  await page.mouse.click(26, 24);
  await page.waitForTimeout(250);
  await page.screenshot({ path: path.join(output, "responsive-drawer.png") });
  await page.setViewportSize({ width: 1024, height: 844 });
  await expectMobileLayout(page, false);
  assert.deepEqual(editable(await projectSnapshot(page)), editable(before));
  const previousCalls = await page.evaluate(() => window.utauttsSynthesisCallCount || 0);
  const previousAudio = await page.evaluate(() => window.utauttsAudioUrl || "");
  await page.mouse.click(32, 820, { delay: 80 });
  try {
    await page.waitForFunction(count => (window.utauttsSynthesisCallCount || 0) > count, previousCalls);
  } catch (error) {
    console.error("Qt call trace:", await page.evaluate(() => window.utauttsCallTrace));
    await page.screenshot({ path: path.join(output, "synthesis-failure.png") });
    throw error;
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expectMobileLayout(page, true);
  await page.setViewportSize({ width: 1024, height: 844 });
  await expectMobileLayout(page, false);
  await page.waitForFunction(previous => window.utauttsAudio && window.utauttsAudioUrl !== previous
    && window.utauttsAudio.readyState >= 1 && window.utauttsAudio.duration > 0, previousAudio, { timeout: 120000 });
  await page.waitForFunction(() => window.utauttsPlaybackEnded === true, null, { timeout: 30000 });
  assert.deepEqual(editable(await projectSnapshot(page)), editable(before));
  assert.equal(await page.evaluate(() => window.utauttsTestWorkerCount), 1);
  console.log("Responsive state preserved across 767 / 768 / 390 / 1024 px");
  console.log("Qt synthesis/playback preserved while switching layouts");
  await checkMobilePagesAndDrag(page);
}

(async () => {
  const assets = staticServer(path.join(output, "r2"), true);
  const site = staticServer(path.join(output, "r2"), false);
  let browser;
  try {
    const assetURL = await listen(assets);
    const siteURL = await listen(site);
    const revision = execFileSync("git", ["rev-parse", "HEAD"], { cwd: root, encoding: "utf8" }).trim();
    execFileSync("go", ["run", "./cmd/tools/cloudflare", "package",
      "--output", path.relative(root, output), "--public-url", assetURL, "--deployment-id", "browser-smoke",
      "--alias", "smoke", "--version", "smoke", "--revision", revision, "--channel", "previews"],
    { cwd: root, stdio: "inherit" });
    manifest = JSON.parse(fs.readFileSync(path.join(output, "upload-manifest.json"), "utf8"));
    const editorURL = siteURL + "/" + manifest.editor;
    browser = await chromium.launch({ headless: true, args: [
      "--use-gl=angle", "--use-angle=swiftshader", "--enable-unsafe-swiftshader",
    ] });
    for (const mode of ["desktop", "mobile", "responsive", "automatic-mobile"]) {
      const mobile = mode === "mobile" || mode === "automatic-mobile";
      const page = await browser.newPage({ locale: "ja-JP",
        viewport: mobile ? { width: 390, height: 844 } : { width: 1280, height: 900 } });
      const errors = [];
      page.on("pageerror", error => { errors.push(error.message); console.error("browser exception:", error.stack); });
      page.on("console", message => {
        if (message.type() === "error") console.error("browser:", message.text());
        if (/ReferenceError|TypeError|Binding loop detected|Detected anchors/.test(message.text()))
          errors.push(message.text());
      });
      await page.addInitScript(() => {
        const NativeWorker = window.Worker;
        let audio;
        Object.defineProperty(window, "utauttsAudio", {
          configurable: true,
          get: () => audio,
          set: value => {
            audio = value;
            value.addEventListener("ended", () => {
              window.utauttsPlaybackEnded = true;
              (window.utauttsPlaybackEnds = window.utauttsPlaybackEnds || []).push(value.currentTime / value.duration);
            });
          },
        });
        const methods = new Map();
        window.utauttsCallTrace = [];
        window.Worker = class extends NativeWorker {
          constructor(url, options) {
            super(url, options);
            if (String(url).includes("engine-worker.js")) {
              window.utauttsTestWorker = this;
              window.utauttsTestWorkerCount = (window.utauttsTestWorkerCount || 0) + 1;
              this.addEventListener("message", event => {
                if (event.data.type !== "callResult") return;
                const response = event.data.response;
                window.utauttsCallTrace.push({ method: methods.get(event.data.id), ok: response.ok,
                  error: response.error, reading: response.result?.reading });
              });
            }
          }
          postMessage(message, ...options) {
            if (message.type === "call") methods.set(message.id, message.method);
            if (message.type === "call" && message.method === "synthesize")
              window.utauttsSynthesisCallCount = (window.utauttsSynthesisCallCount || 0) + 1;
            return super.postMessage(message, ...options);
          }
        };
      });
      await page.goto(editorURL + (mode === "responsive" || mode === "automatic-mobile" ? "" : mobile ? "?mobile=1" : "?mobile=0"));
      assert.equal(await page.locator("#source").getAttribute("href"),
        "https://github.com/yh2237/UtauTTS/tree/" + revision);
      try {
        await page.waitForSelector("#loading.hidden", { state: "attached", timeout: 180000 });
      } catch (error) {
        throw new Error("Qt startup failed: " + await page.locator("#status").textContent(), { cause: error });
      }
      await page.waitForFunction(() => window.utauttsQtModule && window.utauttsQtModule._utauttsCallCompleted);
      assert.deepEqual(errors, [], "startup JavaScript errors");
      await page.waitForFunction(() => Array.from(document.fonts).some(font =>
        font.family === "LINE Seed JP" && font.status === "loaded"));
      const titleFont = await page.locator("#qt-shadow-container .window-name").first()
        .evaluate(element => getComputedStyle(element).fontFamily);
      assert.ok(titleFont.includes("LINE Seed JP"), "Qt's shadow-root window title must use LINE Seed JP");
      console.log("Qt booted:", mode);
      if (mode === "responsive") await completeOnboarding(page, mobile);
      await closeStartupWindow(page);
      await expectMobileLayout(page, mobile);
      if (mode === "responsive") {
        try {
          await checkResponsiveState(page);
        } catch (error) {
          await page.screenshot({ path: path.join(output, "responsive-failure.png") });
          throw error;
        }
      } else if (mode === "automatic-mobile") {
        await page.setViewportSize({ width: 1024, height: 844 });
        await expectMobileLayout(page, false);
        await closeStartupWindow(page);
        await page.setViewportSize({ width: 390, height: 844 });
        await expectMobileLayout(page, true);
      } else {
        await page.setViewportSize({ width: mobile ? 1024 : 390, height: 844 });
        await expectMobileLayout(page, mobile);
      }
      assert.deepEqual(errors, [], "layout JavaScript/QML errors");
      await page.close();
    }
    await capturePhone(browser, editorURL);
    assert.ok(requests.includes("utautts.wasm"), "Qt wasm must load from the asset origin");
    assert.ok(requests.includes("web/dist/openjtalk/dict/sys.dic"));
    assert.ok(requests.some(file => file.startsWith("web/dist/voice/") && file.endsWith(".wav")));
    console.log("Site/R2 browser smoke test passed");
  } finally {
    if (browser) await browser.close();
    await Promise.all([assets, site].map(server => new Promise(resolve => server.close(resolve))));
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
