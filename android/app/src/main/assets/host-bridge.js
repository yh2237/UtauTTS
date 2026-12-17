"use strict";

(() => {
  const host = window.AndroidHost;
  if (!host) return;

  window.utauttsHostSave = function (name, bytes) {
    let token = null;
    try {
      token = host.beginSave(String(name || "utautts.wav"));
      if (!token) return;
      const chunkSize = 256 * 1024;
      for (let offset = 0; offset < bytes.length; offset += chunkSize) {
        const part = bytes.subarray(offset, Math.min(offset + chunkSize, bytes.length));
        let binary = "";
        for (let index = 0; index < part.length; index += 0x8000) {
          binary += String.fromCharCode.apply(null, part.subarray(index, index + 0x8000));
        }
        host.writeSaveChunk(token, btoa(binary));
      }
      host.finishSave(token);
    } catch (error) {
      if (token) {
        try { host.abortSave(token); } catch (_) { /* すでに終わっている。 */ }
      }
      try { host.log("save failed: " + String(error)); } catch (_) { /* 記録できなくても続ける。 */ }
    }
  };

  const originalOpen = typeof window.open === "function" ? window.open.bind(window) : null;
  window.open = function (url) {
    if (typeof url === "string" && /^https?:\/\//i.test(url)) {
      host.openExternal(url);
      return null;
    }
    return originalOpen ? originalOpen.apply(window, arguments) : null;
  };

  let lastDark = null;
  setInterval(() => {
    const container = document.querySelector("#qt-shadow-container");
    const screen = container && container.shadowRoot
      ? container.shadowRoot.querySelector(".qt-screen") : null;
    if (!screen) return;
    const dark = screen.classList.contains("utautts-dark");
    if (dark === lastDark) return;
    lastDark = dark;
    try { host.setDarkMode(dark); } catch (_) { /* テーマ同期は補助的な機能。 */ }
  }, 300);
})();
