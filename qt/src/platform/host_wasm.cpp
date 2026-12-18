#include "platform/host.h"

#include <QDateTime>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QMetaObject>
#include <QTimer>
#include <QWindow>

#include <string>
#include <utility>

#ifdef __EMSCRIPTEN__
#include <emscripten.h>
#include <emscripten/val.h>
#endif

PlatformTimerResolution::PlatformTimerResolution() {}
PlatformTimerResolution::~PlatformTimerResolution() {}

#ifdef __EMSCRIPTEN__

EM_JS(void, installWasmWindowTitleFont, (const char *data, int size), {
    const font = new FontFace("LINE Seed JP", HEAPU8.slice(data, data + size));
    document.fonts.add(font);
    font.load().catch(error => console.warn("window title font could not be loaded", error));
});

EM_JS(void, syncWasmWindowChrome, (int dark), {
    const css = [
        '.qt-screen { --border-width: 1px; }',
        '.qt-window.frameless {',
        '  border-radius: 8px;',
        '  overflow: hidden;',
        '  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.14), 0 12px 32px rgba(0, 0, 0, 0.22), 0 2px 8px rgba(0, 0, 0, 0.12);',
        '}',
        '.qt-window.frameless .qt-window-contents { border-radius: 8px; }',
        '.qt-window.frameless.inactive {',
        '  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.10), 0 6px 18px rgba(0, 0, 0, 0.14), 0 1px 4px rgba(0, 0, 0, 0.08);',
        '}',
        '.qt-screen.utautts-dark .qt-window.frameless {',
        '  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.14), 0 14px 36px rgba(0, 0, 0, 0.56), 0 2px 10px rgba(0, 0, 0, 0.34);',
        '}',
        '.qt-screen.utautts-dark .qt-window.frameless.inactive {',
        '  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.10), 0 8px 20px rgba(0, 0, 0, 0.38), 0 1px 6px rgba(0, 0, 0, 0.24);',
        '}',
        '.qt-window.has-border:not(.maximized) {',
        '  background-color: #f3f3f3;',
        '  border-color: rgba(0, 0, 0, 0.16);',
        '  border-radius: 8px;',
        '  overflow: hidden;',
        '}',
        '.qt-window.has-border.has-shadow {',
        '  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.22), 0 2px 8px rgba(0, 0, 0, 0.12);',
        '}',
        '.qt-window.has-border > .title-bar {',
        '  height: 36px;',
        '  padding: 0 0 0 12px;',
        '  background-color: #f3f3f3;',
        '  border-bottom: 1px solid #d4d4d4;',
        '}',
        '.qt-window .title-bar .window-name {',
        '  font-family: "LINE Seed JP", system-ui, sans-serif;',
        '  font-size: 13px;',
        '  color: #1a1a1a;',
        '}',
        '.qt-window.has-border > .title-bar .image-button { width: 42px; height: 36px; }',
        '.qt-window.has-border > .title-bar .action-button:hover { background-color: rgba(0, 0, 0, 0.06); }',
        '.qt-window.has-border > .title-bar .action-button:hover img { filter: none; }',
        '.qt-window.has-border > .title-bar .action-button:last-child:hover { background-color: #c42b1c; }',
        '.qt-window.has-border > .title-bar .action-button:last-child:hover img { filter: brightness(0) invert(1); }',
        '.qt-screen.utautts-dark .qt-window.has-border:not(.maximized) {',
        '  background-color: #202020;',
        '  border-color: rgba(255, 255, 255, 0.14);',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border.has-shadow {',
        '  box-shadow: 0 14px 36px rgba(0, 0, 0, 0.56), 0 2px 10px rgba(0, 0, 0, 0.34);',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar {',
        '  background-color: #202020;',
        '  border-bottom-color: #353535;',
        '}',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .window-name { color: #ffffff; }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .image-button img { filter: brightness(0) invert(1); }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .action-button:hover { background-color: rgba(255, 255, 255, 0.08); }',
        '.qt-screen.utautts-dark .qt-window.has-border > .title-bar .action-button:last-child:hover { background-color: #c42b1c; }'
    ].join('\n');
    for (const container of document.querySelectorAll("#qt-shadow-container")) {
        const root = container.shadowRoot;
        if (!root) continue;
        let style = root.querySelector("#utautts-window-chrome");
        if (!style) {
            style = document.createElement("style");
            style.id = "utautts-window-chrome";
            root.appendChild(style);
        }
        if (style.textContent !== css) style.textContent = css;
        for (const screen of root.querySelectorAll(".qt-screen")) {
            screen.classList.toggle("utautts-dark", !!dark);
        }
    }
});

namespace {

HostCallbacks g_callbacks;

void wasmDownloadBytes(const QString &fileName, const QByteArray &data) {
    emscripten::val view = emscripten::val(emscripten::typed_memory_view(
            data.size(), reinterpret_cast<const unsigned char *>(data.constData())));
    emscripten::val bytes = emscripten::val::global("Uint8Array").new_(view);
    emscripten::val hostSave = emscripten::val::global("utauttsHostSave");
    if (!hostSave.isUndefined() && !hostSave.isNull()
            && hostSave.typeOf().as<std::string>() == "function") {
        hostSave(fileName.toStdString(), bytes);
        return;
    }
    emscripten::val parts = emscripten::val::array();
    parts.call<void>("push", bytes);
    emscripten::val blob = emscripten::val::global("Blob").new_(parts);
    emscripten::val document = emscripten::val::global("document");
    emscripten::val url = emscripten::val::global("URL").call<emscripten::val>(
            "createObjectURL", blob);
    emscripten::val anchor = document.call<emscripten::val>(
            "createElement", std::string("a"));
    anchor.set("href", url);
    anchor.set("download", fileName.toStdString());
    emscripten::val body = document["body"];
    body.call<void>("appendChild", anchor);
    anchor.call<void>("click");
    body.call<void>("removeChild", anchor);
    emscripten::val::global("URL").call<void>("revokeObjectURL", url);
}

QByteArray readGoFsBytes(const QString &path) {
    emscripten::val fs = emscripten::val::global("utauttsFs");
    if (fs.isUndefined() || fs.isNull() || path.isEmpty()) {
        return {};
    }
    emscripten::val bytes = fs.call<emscripten::val>("readFile", path.toStdString());
    if (bytes.isUndefined() || bytes.isNull()) {
        return {};
    }
    const unsigned length = bytes["length"].as<unsigned>();
    QByteArray data;
    data.resize(static_cast<int>(length));
    emscripten::val view = emscripten::val(emscripten::typed_memory_view(
            length, reinterpret_cast<unsigned char *>(data.data())));
    view.call<void>("set", bytes);
    return data;
}

// タブを閉じたときの警告と自動保存のため、未保存の状態と内容をブラウザへ渡す。
// QMLの窓はC++から直接は見えないため、最上位の窓から読む。
void publishWasmProjectState() {
    QObject *root = nullptr;
    for (QWindow *window : QGuiApplication::topLevelWindows()) {
        if (window->property("projectDirty").isValid()) {
            root = window;
            break;
        }
    }
    if (!root) {
        return;
    }
    const bool dirty = root->property("projectDirty").toBool();
    emscripten::val setUnsaved = emscripten::val::global("utauttsSetUnsaved");
    if (!setUnsaved.isUndefined()) {
        setUnsaved(dirty);
    }
    if (!dirty) {
        return;
    }
    static qint64 lastSnapshotMS = 0;
    const qint64 now = QDateTime::currentMSecsSinceEpoch();
    if (now - lastSnapshotMS < 20000) {
        return;
    }
    lastSnapshotMS = now;
    QVariant data;
    if (!QMetaObject::invokeMethod(root, "projectData", Q_RETURN_ARG(QVariant, data))) {
        return;
    }
    const QByteArray json = QJsonDocument::fromVariant(data).toJson(QJsonDocument::Compact);
    emscripten::val autosave = emscripten::val::global("utauttsAutosave");
    if (!autosave.isUndefined() && !json.isEmpty()) {
        autosave(std::string(json.constData(), static_cast<size_t>(json.size())));
    }
}

} // namespace

extern "C" EMSCRIPTEN_KEEPALIVE void utauttsRefreshMetadata() {
    if (g_callbacks.refreshMetadata) {
        g_callbacks.refreshMetadata();
    }
}

extern "C" EMSCRIPTEN_KEEPALIVE void utauttsProjectFilePicked() {
    if (g_callbacks.projectPicked) {
        g_callbacks.projectPicked();
    }
}

extern "C" EMSCRIPTEN_KEEPALIVE void utauttsVoicebankArchivesPicked() {
    if (g_callbacks.voicebankArchivesPicked) {
        g_callbacks.voicebankArchivesPicked();
    }
}

extern "C" EMSCRIPTEN_KEEPALIVE void utauttsCallCompleted() {
    if (g_callbacks.callCompleted) {
        g_callbacks.callCompleted();
    }
}

#endif

bool platformInitialize() {
    return true;
}

bool platformEnsureRuntime(QString *) {
    return true;
}

bool platformShowMessageBox(const QString &, const QString &, bool) {
    return false;
}

void platformSyncWindowChrome(bool dark) {
#ifdef __EMSCRIPTEN__
    syncWasmWindowChrome(dark ? 1 : 0);
#else
    Q_UNUSED(dark);
#endif
}

void platformInstallWindowTitleFont(const QByteArray &data) {
#ifdef __EMSCRIPTEN__
    installWasmWindowTitleFont(data.constData(), static_cast<int>(data.size()));
#else
    Q_UNUSED(data);
#endif
}

bool platformFileExists(const QString &path) {
#ifdef __EMSCRIPTEN__
    const auto fs = emscripten::val::global("utauttsFs");
    return !fs.isUndefined() && !fs.isNull() && fs.call<bool>("exists", path.toStdString());
#else
    Q_UNUSED(path);
    return false;
#endif
}

void platformRemoveFile(const QString &path) {
#ifdef __EMSCRIPTEN__
    const auto remove = emscripten::val::global("utauttsRemoveFile");
    if (!remove.isUndefined())
        remove(path.toStdString());
#else
    Q_UNUSED(path);
#endif
}

QByteArray platformReadFile(const QString &path) {
#ifdef __EMSCRIPTEN__
    return readGoFsBytes(path);
#else
    Q_UNUSED(path);
    return {};
#endif
}

QString platformFileUrl(const QString &path) {
#ifdef __EMSCRIPTEN__
    emscripten::val function = emscripten::val::global("utauttsFileUrl");
    if (function.isUndefined()) {
        return QString();
    }
    return QString::fromStdString(function(path.toStdString()).as<std::string>());
#else
    Q_UNUSED(path);
    return {};
#endif
}

void platformDownloadBytes(const QString &fileName, const QByteArray &data) {
#ifdef __EMSCRIPTEN__
    wasmDownloadBytes(fileName, data);
#else
    Q_UNUSED(fileName);
    Q_UNUSED(data);
#endif
}

void platformClearAutosave() {
#ifdef __EMSCRIPTEN__
    emscripten::val clearAutosave = emscripten::val::global("utauttsClearAutosave");
    if (!clearAutosave.isUndefined())
        clearAutosave();
#endif
}

void platformSetHostCallbacks(HostCallbacks callbacks) {
#ifdef __EMSCRIPTEN__
    g_callbacks = std::move(callbacks);
#else
    Q_UNUSED(callbacks);
#endif
}

void platformStartAutosave(QObject *parent) {
#ifdef __EMSCRIPTEN__
    auto *autosaveTimer = new QTimer(parent);
    autosaveTimer->setInterval(2000);
    QObject::connect(autosaveTimer, &QTimer::timeout, parent, [] { publishWasmProjectState(); });
    autosaveTimer->start();
#else
    Q_UNUSED(parent);
#endif
}

bool platformUsesAsyncMode() {
#ifdef __EMSCRIPTEN__
    emscripten::val asyncFlag = emscripten::val::global("utauttsAsyncMode");
    return !asyncFlag.isUndefined() && asyncFlag.as<bool>();
#else
    return false;
#endif
}

bool platformHasAsyncCall() {
#ifdef __EMSCRIPTEN__
    return !emscripten::val::global("utauttsCallAsync").isUndefined();
#else
    return false;
#endif
}

void platformStartAsyncCall(const QByteArray &method, const QByteArray &requestJSON, qulonglong id) {
#ifdef __EMSCRIPTEN__
    emscripten::val function = emscripten::val::global("utauttsCallAsync");
    if (function.isUndefined()) {
        return;
    }
    function(std::string(method.constData(), method.size()),
             std::string(requestJSON.constData(), requestJSON.size()),
             static_cast<double>(id));
#else
    Q_UNUSED(method);
    Q_UNUSED(requestJSON);
    Q_UNUSED(id);
#endif
}

bool platformTakePendingCall(qulonglong *id, QString *json) {
#ifdef __EMSCRIPTEN__
    emscripten::val idValue = emscripten::val::global("utauttsPendingResultId");
    if (idValue.isUndefined()) {
        return false;
    }
    emscripten::val jsonValue = emscripten::val::global("utauttsPendingResultJson");
    *id = static_cast<qulonglong>(idValue.as<double>());
    *json = jsonValue.isUndefined()
            ? QString() : QString::fromStdString(jsonValue.as<std::string>());
    return true;
#else
    Q_UNUSED(id);
    Q_UNUSED(json);
    return false;
#endif
}

bool platformPickVoiceDirectory() {
#ifdef __EMSCRIPTEN__
    emscripten::val function = emscripten::val::global("utauttsPickVoiceDirectory");
    if (!function.isUndefined()) {
        function();
    }
    return true;
#else
    return false;
#endif
}

FilePickStart platformStartFilePick(const QString &kind, QString *error) {
    Q_UNUSED(error);
#ifdef __EMSCRIPTEN__
    const char *name = kind == QStringLiteral("voicebank")
            ? "utauttsPickVoicebankArchives" : "utauttsPickProjectFile";
    emscripten::val function = emscripten::val::global(name);
    if (function.isUndefined()) {
        return FilePickStart::Unsupported;
    }
    function();
    return FilePickStart::Callback;
#else
    Q_UNUSED(kind);
    return FilePickStart::Unsupported;
#endif
}

QString platformTakeFilePickResult() {
    return {};
}

bool platformTakePickedVoicebankArchives(QVariantList *archives) {
#ifdef __EMSCRIPTEN__
    emscripten::val paths = emscripten::val::global("utauttsVoicebankZipPaths");
    if (paths.isUndefined()) {
        return false;
    }
    const unsigned length = paths["length"].as<unsigned>();
    for (unsigned index = 0; index < length; ++index) {
        archives->append(QString::fromStdString(paths[index].as<std::string>()));
    }
    return true;
#else
    Q_UNUSED(archives);
    return false;
#endif
}

QByteArray platformReadPickedProject() {
#ifdef __EMSCRIPTEN__
    return readGoFsBytes(QStringLiteral("/tmp/utautts-open-project.utautts"));
#else
    return {};
#endif
}

bool platformSaveFile(const QString &, const QString &, const QString &,
                      QString *, QString *, bool) {
    return false;
}

bool platformSaveBytes(const QByteArray &, const QString &, const QString &,
                       QString *, QString *, bool) {
    return false;
}
