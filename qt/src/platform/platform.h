#pragma once

#include <QByteArray>
#include <QDir>
#include <QObject>
#include <QString>

bool platformIsWeb();
bool platformIsAndroid();
bool platformHasFfmpegBackend();
bool platformPathsEqual(const QString &a, const QString &b);
void platformConfigureStartupEnvironment();
void platformPrependSearchPath(const QString &path);
QDir platformResourceRoot();
QByteArray platformNativeConfig();
QString platformDocumentsDirectory();
QString platformDefaultExportDirectory();
QString platformPathKey(const QString &path);
QString platformExecutableSuffix();
bool platformSetExecutable(const QString &path);
QDir platformInstallationRoot();
bool platformUpdaterProcessAlive(qint64 pid);

class Platform : public QObject {
    Q_OBJECT
    Q_PROPERTY(bool isDesktop READ isDesktop CONSTANT)
    Q_PROPERTY(bool isWeb READ isWeb CONSTANT)
    Q_PROPERTY(bool isAndroid READ isAndroid CONSTANT)
    Q_PROPERTY(bool isMobile READ isMobile NOTIFY layoutChanged)
    Q_PROPERTY(bool hasNativeFileDialog READ hasNativeFileDialog CONSTANT)
    Q_PROPERTY(bool hasExternalTools READ hasExternalTools CONSTANT)
    Q_PROPERTY(bool hasFfmpegBackend READ hasFfmpegBackend CONSTANT)
    Q_PROPERTY(QString name READ name NOTIFY layoutChanged)
public:
    explicit Platform(QObject *parent = nullptr);

    bool isDesktop() const;
    bool isWeb() const;
    bool isAndroid() const;
    bool isMobile() const;
    bool isTouch() const;
    bool hasNativeFileDialog() const;
    bool hasExternalTools() const;
    bool hasFfmpegBackend() const;
    QString name() const;
    Q_INVOKABLE void updateViewportWidth(qreal width);
    // セルフテストが、デスクトップ版でモバイルの画面を撮るのに使う。
    void setMobilePreview(bool mobile);
    static Platform *instance();

signals:
    void layoutChanged();

private:
    int m_mobileOverride = -1;
    bool m_mobilePreview = false;
    bool m_mobile = false;
};

void registerPlatformSingleton();
