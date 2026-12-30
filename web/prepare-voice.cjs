"use strict";


const fs = require("node:fs");
const path = require("node:path");

const DIST = path.join(__dirname, "dist");
const ADAPTATIONS = "/cache/UtauTTS/voice-adaptation/";

require(path.join(DIST, "wasm_exec.js"));
const { installVirtualFs } = require("./fs-shim.js");
const { createWorldBridge } = require("./world-bridge.js");

function mountTree(virtualFs, hostDir, guestDir) {
  for (const entry of fs.readdirSync(hostDir, { withFileTypes: true })) {
    const host = path.join(hostDir, entry.name), guest = guestDir + "/" + entry.name;
    if (entry.isDirectory()) mountTree(virtualFs, host, guest);
    else virtualFs.mountFile(guest, new Uint8Array(fs.readFileSync(host)));
  }
}

function call(method, request) {
  const response = JSON.parse(globalThis.utauttsWasm.call(method, JSON.stringify(request || {})));
  if (!response.ok) throw new Error(method + ": " + response.error);
  return response.result;
}

(async () => {
  const virtualFs = installVirtualFs({ cwd: "/" });
  mountTree(virtualFs, path.join(DIST, "models"), "/models");
  if (fs.existsSync(path.join(DIST, "voice"))) mountTree(virtualFs, path.join(DIST, "voice"), "/voice");
  globalThis.utauttsWorld = createWorldBridge(await require(path.join(DIST, "world", "utautts-world.js"))());

  const go = new Go();
  go.env = { TMPDIR: "/tmp", XDG_CACHE_HOME: "/cache" };
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(path.join(DIST, "utautts.wasm")), go.importObject);
  go.run(instance);
  while (!globalThis.utauttsWasm?.call) await new Promise(resolve => setTimeout(resolve, 20));

  for (const { id: voicebank_id } of call("voicebanks").voicebanks)
    for (const { id: language } of call("languages").languages)
      call("prepareVoice", { voicebank_id, language });

  const files = {};
  for (const file of virtualFs.listFiles().filter(file => file.startsWith(ADAPTATIONS)))
    files[file.slice(ADAPTATIONS.length)] = Buffer.from(virtualFs.readFile(file)).toString("utf8");
  fs.writeFileSync(path.join(DIST, "voice-adaptation.json"), JSON.stringify(files));
  console.log("voice adaptations:", Object.keys(files).length);
  process.exit(0);
})().catch(error => {
  console.error(error);
  process.exit(1);
});
