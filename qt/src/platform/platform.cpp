#include "platform/platform.h"

#include <QtQml>
#include <QUrlQuery>

#ifdef UTAUTTS_WASM
#include <emscripten/val.h>
#endif

Platform::Platform(QObject *parent)
    : QObject(parent) {
#ifdef Q_OS_ANDROID
    m_mobile = true;
#endif
#ifdef UTAUTTS_WASM
    const auto window = emscripten::val::global("window");
    const QString search = QString::fromStdString(window["location"]["search"].as<std::string>());
    const QString override = QUrlQuery(search.startsWith('?') ? search.mid(1) : search)
            .queryItemValue(QStringLiteral("mobile"));
    if (override == QLatin1String("1"))
        m_mobileOverride = 1;
    else if (override == QLatin1String("0"))
        m_mobileOverride = 0;
    if (!window["innerWidth"].isUndefined())
        updateViewportWidth(window["innerWidth"].as<double>());
#endif
}

bool Platform::isWeb() const {
#ifdef UTAUTTS_WASM
    return true;
#else
    return false;
#endif
}

bool Platform::isAndroid() const {
#ifdef Q_OS_ANDROID
    return true;
#else
    return false;
#endif
}

bool Platform::isDesktop() const {
    return !isWeb() && !isAndroid();
}

bool Platform::isMobile() const {
    return m_mobile;
}

namespace {

// タッチ端末かどうかは画面幅ではなく入力方式で決める。
bool hasCoarsePointer() {
#ifdef UTAUTTS_WASM
    const auto window = emscripten::val::global("window");
    if (window["matchMedia"].isUndefined())
        return false;
    const auto query = window.call<emscripten::val>("matchMedia",
                                                    std::string("(pointer: coarse)"));
    if (query.isNull() || query.isUndefined())
        return false;
    const auto matches = query["matches"];
    return !matches.isUndefined() && matches.as<bool>();
#else
    return false;
#endif
}

} // namespace

void Platform::updateViewportWidth(qreal width) {
#ifdef UTAUTTS_WASM
    // QMLの初期サイズや窓装飾に左右されないブラウザの表示幅を使う。
    const auto viewport = emscripten::val::global("window")["innerWidth"];
    if (!viewport.isUndefined())
        width = viewport.as<double>();
#endif
    // タッチ端末は向きに関係なくモバイル扱いにする。幅はタッチ非対応の端末だけで使う。
    const bool mobile = m_mobilePreview || isAndroid() || (isWeb() && (m_mobileOverride >= 0
            ? m_mobileOverride == 1
            : hasCoarsePointer() || (width > 0 && width < 768)));
#ifdef UTAUTTS_WASM
    const auto screen = emscripten::val::global("document")
            .call<emscripten::val>("getElementById", std::string("screen"));
    if (!screen.isNull() && !screen.isUndefined())
        screen.call<void>("setAttribute", std::string("data-layout"),
                          std::string(mobile ? "mobile" : "desktop"));
#endif
    if (mobile == m_mobile)
        return;
    m_mobile = mobile;
    emit layoutChanged();
}

bool Platform::hasNativeFileDialog() const {
    return isDesktop();
}

bool Platform::hasExternalTools() const {
    return isDesktop();
}

bool Platform::hasFfmpegBackend() const {
#if defined(Q_OS_LINUX) || defined(Q_OS_ANDROID)
    return false;
#else
    return isDesktop();
#endif
}

QString Platform::name() const {
    if (isAndroid())
        return QStringLiteral("android");
    if (!isWeb())
        return QStringLiteral("desktop");
    return isMobile() ? QStringLiteral("web-mobile") : QStringLiteral("web");
}

void Platform::setMobilePreview(bool mobile) {
    m_mobilePreview = mobile;
    updateViewportWidth(0);
}

Platform *Platform::instance() {
    static Platform *instance = new Platform();
    return instance;
}

void registerPlatformSingleton() {
    qmlRegisterSingletonInstance("UtauTTS.Platform", 1, 0, "Platform", Platform::instance());
}
