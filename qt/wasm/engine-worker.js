"use strict";

importScripts("./asset-paths.js");
const config = JSON.parse(new URL(location.href).searchParams.get("config") || "{}");
const paths = createUtauTTSAssetPaths(location.href, config);
const ENGINE_BASE = paths.engineBaseURL;
importScripts(...[
  "wasm_exec.js", "fs-shim.js", "openjtalk-bridge.js", "world-bridge.js",
  "openjtalk/utautts-openjtalk.js", "world/utautts-world.js", "reference-inference.js",
].map(file => paths.engine(file)));
const REFERENCE_BASE = paths.referenceBaseURL;
// 参照照合の索引はGoが作る。作るのに時間がかかるため、Cache Storageに残して次に開いたときに戻す。
const INDEX_DIR = "/cache/UtauTTS/reference-index/";
const INDEX_CACHE = "utautts-reference-index-v1";
const DICT_PATH = "/dict";
const MIRROR_EXTENSIONS = new Set([
  "wav", "txt", "lab", "ustx", "exo", "png", "jpg", "jpeg", "bmp", "gif",
]);

let virtualFs = null;
let referenceInference = null;
let referenceLexicon = null;
let resolveInferencePort = null;

// requestInferencePortは、ページに推論用のWorkerを作ってもらい、そのMessagePortを受け取る。
function requestInferencePort() {
  return new Promise(resolve => {
    resolveInferencePort = resolve;
    self.postMessage({ type: "needInferencePort" });
  });
}

async function fetchAsset(url) {
  const response = await fetch(url);
  if (!response.ok) throw new Error(url + " HTTP " + response.status);
  return response;
}

function status(text) {
  self.postMessage({ type: "status", text });
}

function waitFor(predicate, timeoutMS) {
  return new Promise((resolve, reject) => {
    const deadline = Date.now() + timeoutMS;
    const tick = () => {
      if (predicate()) return resolve();
      if (Date.now() > deadline) return reject(new Error("timeout"));
      setTimeout(tick, 20);
    };
    tick();
  });
}

function snapshot() {
  return virtualFs.fileVersions();
}

function changedFiles(before) {
  const files = [];
  for (const [path, version] of virtualFs.fileVersions()) {
    if (before.get(path) === version) {
      continue;
    }
    const ext = path.slice(path.lastIndexOf(".") + 1).toLowerCase();
    if (!MIRROR_EXTENSIONS.has(ext)) {
      continue;
    }
    if (path.startsWith("/cache/") || path.startsWith("/tmp/utautts-inference/")) continue;
    if (path.startsWith("/voice/") && ext === "wav") continue;
    const data = virtualFs.readFile(path);
    if (!data) continue;
    const copy = data.slice();
    files.push({ path, bytes: copy.buffer });
  }
  return files;
}

async function loadOpenJTalk() {
  status("辞書を読み込み中…");
  const openjtalk = await createUtauTTSOpenJTalk({
    locateFile: (file) => ENGINE_BASE + "openjtalk/" + file,
  });
  openjtalk.FS.mkdir(DICT_PATH);
  const dictBase = paths.dictBaseURL;
  const dictManifestURL = paths.dictManifestURL;
  const manifest = await (await fetchAsset(dictManifestURL)).json();
  let loaded = 0;
  await Promise.all(manifest.files.map(async name => {
    openjtalk.FS.writeFile(
      DICT_PATH + "/" + name,
      new Uint8Array(await (await fetchAsset(dictBase + encodeURIComponent(name))).arrayBuffer())
    );
    loaded++;
    status("辞書を読み込み中… (" + loaded + "/" + manifest.files.length + ")");
  }));
  const bridge = createOpenJTalkBridge(openjtalk);
  bridge.init(DICT_PATH);
  globalThis.utauttsOpenJTalk = bridge;
}

async function loadWorld() {
  status("WORLDを読み込み中…");
  if (self.crossOriginIsolated) {
    let mainBlobURL = null;
    let workerBlobURL = null;
    try {
      const mainText = await fetchAsset(paths.engine("world/utautts-world-mt.js")).then(r => r.text());
      mainBlobURL = URL.createObjectURL(new Blob([mainText], { type: "application/javascript" }));
      if (mainText.includes(".worker.js")) {
        const workerText = await fetchAsset(paths.engine("world/utautts-world-mt.worker.js")).then(r => r.text());
        workerBlobURL = URL.createObjectURL(new Blob([workerText], { type: "application/javascript" }));
      }
      importScripts(mainBlobURL);
      const threads = Math.min(8, Math.max(2, navigator.hardwareConcurrency || 4));
      const world = await Promise.race([
        createUtauTTSWorldMT({
          mainScriptUrlOrBlob: mainBlobURL,
          locateFile: (file) => (workerBlobURL && file.endsWith(".worker.js")) ? workerBlobURL : ENGINE_BASE + "world/" + file,
        }),
        new Promise((_, reject) => setTimeout(() => reject(new Error("multithreaded WORLD init timeout")), 5000)),
      ]);
      const bridge = createWorldBridge(world);
      if (bridge.setThreads) bridge.setThreads(threads);
      globalThis.utauttsWorld = bridge;
      return;
    } catch (error) {
      if (mainBlobURL) URL.revokeObjectURL(mainBlobURL);
      if (workerBlobURL) URL.revokeObjectURL(workerBlobURL);
      console.warn("multithreaded WORLD unavailable, falling back to single-threaded", error);
    }
  }
  const world = await createUtauTTSWorld({
    locateFile: (file) => ENGINE_BASE + "world/" + file,
  });
  globalThis.utauttsWorld = createWorldBridge(world);
}

async function loadModels() {
  status("モデルを読み込み中…");
  await Promise.all([
    (async () => {
      const manifest = await (await fetchAsset(ENGINE_BASE + "models/manifest.json")).json();
      await Promise.all((manifest.models || []).map(async name => {
        virtualFs.mountFile(
          "/models/" + name,
          new Uint8Array(await (await fetchAsset(ENGINE_BASE + "models/" + encodeURIComponent(name))).arrayBuffer())
        );
      }));
    })(),
  ]);
}

// mountReferenceFilesは、Goが参照照合で読む設定を置く。モデルはONNX Runtime Webが読むので置かない。
async function mountReferenceFiles() {
  let listed;
  try {
    listed = await (await fetchAsset(REFERENCE_BASE + "fs/inference.json")).arrayBuffer();
  } catch (error) {
    return;
  }
  virtualFs.mountFile("/models/reference/inference.json", new Uint8Array(listed));
  const configs = ["config.json"];
  if (JSON.parse(new TextDecoder().decode(listed)).models.includes("kokoro-v1_1-zh")) configs.push("kokoro-zh/config.json");
  await Promise.all(configs.map(async name => {
    virtualFs.mountFile("/models/reference/" + name, new Uint8Array(await (await fetchAsset(REFERENCE_BASE + "fs/" + name)).arrayBuffer()));
  }));
  referenceInference = createReferenceInference({ baseURL: REFERENCE_BASE, virtualFs, status, requestPort: requestInferencePort });
}

async function restoreIndexes() {
  try {
    const cache = await caches.open(INDEX_CACHE);
    for (const request of await cache.keys()) {
      const name = new URL(request.url).pathname.split("/").pop();
      virtualFs.mountFile(INDEX_DIR + name, new Uint8Array(await (await cache.match(request)).arrayBuffer()));
    }
  } catch (error) {
    console.warn("reference index cache unavailable", error);
  }
}

// storeIndexesは、この呼び出しで作った索引を残し、Goが消した索引を消す。
async function storeIndexes(before) {
  const after = virtualFs.fileVersions();
  const changed = [], removed = [];
  for (const [path, version] of after)
    if (path.startsWith(INDEX_DIR) && path.endsWith(".utsp") && before.get(path) !== version) changed.push(path);
  for (const path of before.keys())
    if (path.startsWith(INDEX_DIR) && (path.endsWith(".utsp") || path.endsWith(".idx")) && !after.has(path)) removed.push(path);
  if (changed.length === 0 && removed.length === 0) return;
  try {
    const cache = await caches.open(INDEX_CACHE);
    const url = path => new URL(path.slice(INDEX_DIR.length), "https://utautts.invalid/index/").href;
    for (const path of changed) await cache.put(url(path), new Response(virtualFs.readFile(path).slice()));
    for (const path of removed) await cache.delete(url(path));
  } catch (error) {
    console.warn("reference index was not stored", error);
  }
}

// mountLexiconは、英語の辞書（約6MB）を英語を初めて使うときに置く。
function mountLexicon() {
  if (!referenceLexicon) {
    referenceLexicon = Promise.all(["us_gold.json", "us_silver.json"].map(async name => {
      virtualFs.mountFile("/models/reference/" + name, new Uint8Array(await (await fetchAsset(REFERENCE_BASE + "fs/" + name)).arrayBuffer()));
    })).catch(error => {
      referenceLexicon = null;
      throw error;
    });
  }
  return referenceLexicon;
}

let prebuiltIndexesPromise = null;
function mountPrebuiltIndexes() {
  if (!prebuiltIndexesPromise) {
    prebuiltIndexesPromise = (async () => {
      try {
        const res = await fetch(REFERENCE_BASE + "indexes/manifest.json");
        if (!res.ok) return;
        const manifest = await res.json();
        const files = Array.isArray(manifest.indexes) ? manifest.indexes : [];
        for (const name of files) {
          if (typeof name !== "string" || !name.endsWith(".utsp") || name.includes("/") || name.includes("\\")) continue;
          const guest = INDEX_DIR + name;
          if (virtualFs.readFile(guest)) continue;
          status("参照照合の索引をダウンロード中…");
          const fileRes = await fetch(REFERENCE_BASE + "indexes/" + encodeURIComponent(name));
          if (!fileRes.ok) continue;
          virtualFs.mountFile(guest, new Uint8Array(await fileRes.arrayBuffer()));
        }
      } catch (error) {
        // 事前構築済みの索引がなければ通常の構築へ進む。
      }
    })();
  }
  return prebuiltIndexesPromise;
}

function requestField(requestJSON, key) {
  try {
    return JSON.parse(requestJSON || "{}")[key] || "";
  } catch (error) {
    return "";
  }
}

function requestLanguage(requestJSON) {
  return requestField(requestJSON, "language");
}

async function init() {
  status("エンジンを初期化中…");
  const go = new Go();
  go.env = { ...go.env, TMPDIR: "/tmp", XDG_CACHE_HOME: "/cache" };
  const wasm = (async () => {
    const response = await fetchAsset(ENGINE_BASE + "utautts.wasm");
    if (response.headers.get("Content-Type")?.split(";")[0].trim() === "application/wasm")
      return WebAssembly.instantiateStreaming(response, go.importObject);
    return WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  })();
  const assets = (async () => {
    let voiceManifest = null;
    try {
      voiceManifest = await (await fetchAsset(ENGINE_BASE + "voice/manifest.json")).json();
    } catch (error) {
      console.warn("bundled voice manifest unavailable", error);
    }
    virtualFs = installVirtualFs({
      cwd: "/",
      remote: voiceManifest && voiceManifest.files ? {
        prefix: "/voice",
        baseURL: ENGINE_BASE + "voice/",
        files: voiceManifest.files,
      } : null,
    });
    await Promise.all([loadModels(), mountReferenceFiles()]);
    if (referenceInference) await restoreIndexes();
  })();
  const [{ instance }] = await Promise.all([wasm, assets]);
  go.run(instance);
  await waitFor(() => globalThis.utauttsWasm && globalThis.utauttsWasm.call, 30000);
  self.postMessage({ type: "ready" });
}

let runtimePromise = null;
let runtimeKicked = false;
function ensureRuntime() {
  if (!runtimePromise) {
    runtimePromise = (async () => {
      const results = await Promise.allSettled([
        globalThis.utauttsOpenJTalk ? null : loadOpenJTalk(),
        globalThis.utauttsWorld ? null : loadWorld(),
      ]);
      for (const result of results)
        if (result.status === "rejected") throw result.reason;
    })().catch(error => {
      runtimePromise = null;
      throw error;
    });
  }
  return runtimePromise;
}

function handleMountFile(path, buffer) {
  virtualFs.mountFile(path, new Uint8Array(buffer));
}

async function handleCall(id, method, requestJSON) {
  if (method === "synthesize" || method === "analyze" || method === "predictProsody") {
    try {
      await ensureRuntime();
    } catch (error) {
      self.postMessage({
        type: "callResult", id,
        response: { ok: false, error: String((error && error.message) || error) },
        files: [],
      });
      return;
    }
  }
  const before = snapshot();
  let response;
  try {
    const synthMethod = method === "synthesize" ? requestField(requestJSON, "method") : "";
    if (method === "synthesize" && synthMethod !== "reference-matching") {
      const prepared = JSON.parse(globalThis.utauttsWasm.call("prefetchSources", requestJSON || "{}"));
      if (prepared.ok && Array.isArray(prepared.result)) {
        await virtualFs.prefetchFiles(prepared.result);
      }
    }
    const language = requestLanguage(requestJSON);
    if (referenceInference && language === "en") await mountLexicon();
    if (referenceInference && synthMethod === "reference-matching") await mountPrebuiltIndexes();
    const call = (name, json) => globalThis.utauttsWasm.call(name, json || "{}");
    response = JSON.parse(call(method, requestJSON));
    // 参照照合の推論はGoの中で待てないため、ここで求めて渡し、同じ呼び出しをやり直す。
    // 読み、索引の特徴量、照合の特徴量の順に頼まれることがある。
    const logs = [];
    for (let round = 0; referenceInference && response && Array.isArray(response.need) && round < 8; round++) {
      await referenceInference.run(response.need, call, logs);
      response = JSON.parse(call(method, requestJSON));
    }
    if (logs.length > 0 && response && response.ok && response.result) {
      response.result.logs = logs.concat(response.result.logs || []);
    } else if (logs.length > 0 && response && !response.ok) {
      response.error = logs.concat(response.error).join("\n");
    }
  } catch (error) {
    response = { ok: false, error: String((error && error.message) || error) };
  }
  if (method === "voicebanks" && response && response.ok && response.result) {
    const banks = response.result.voicebanks || [];
    for (const bank of banks) {
      if (bank && bank.image_path) {
        try { virtualFs.readFile(bank.image_path); } catch (error) { /* 画像なしでも一覧を返す。 */ }
      }
    }
  }
  if (referenceInference) await storeIndexes(before);
  const files = changedFiles(before);
  const after = virtualFs.fileVersions();
  const removed = Array.from(before.keys()).filter(path => !after.has(path));
  self.postMessage(
    { type: "callResult", id, response, files, removed },
    files.map((file) => file.bytes)
  );
  // 一覧表示を優先し、辞書とWORLDは後で読み込む。
  if (!runtimeKicked && method === "settings") {
    runtimeKicked = true;
    ensureRuntime().catch((error) => console.error("runtime preload failed", error));
  }
}

let callChain = Promise.resolve();

self.onmessage = (event) => {
  const data = event.data || {};
  try {
    if (data.type === "inferencePort") {
      resolveInferencePort(data.port);
    } else if (data.type === "mountFile") {
      callChain = callChain.then(() => handleMountFile(data.path, data.bytes))
        .catch(error => self.postMessage({ type: "error", message: String(error) }));
    } else if (data.type === "removeFile") {
      callChain = callChain.then(() => {
        if (virtualFs && virtualFs.readFile(data.path)) virtualFs._unlink(data.path);
      }).catch(error => self.postMessage({ type: "error", message: String(error) }));
    } else if (data.type === "call") {
      // 非同期のランタイム読み込みを含むため直列化する。
      callChain = callChain
        .then(() => handleCall(data.id, data.method, data.request))
        .catch((error) => {
          self.postMessage({
            type: "callResult", id: data.id,
            response: { ok: false, error: String((error && error.message) || error) },
            files: [],
          });
        });
    }
  } catch (error) {
    const message = String((error && error.message) || error);
    if (data.id !== undefined) {
      self.postMessage({ type: "callResult", id: data.id, response: { ok: false, error: message }, files: [] });
    } else {
      self.postMessage({ type: "error", message });
    }
  }
};

init().catch((error) => {
  self.postMessage({ type: "error", message: String((error && error.message) || error) });
});
