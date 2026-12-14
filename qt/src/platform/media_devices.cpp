#include "platform/media.h"

#include <QAudioDevice>
#include <QMediaDevices>

struct MediaDevices::Impl {
    QList<QAudioDevice> devices;
    QAudioDevice defaultDevice;
    bool loaded = false;
    void load() {
        if (loaded)
            return;
        loaded = true;
        devices = QMediaDevices::audioOutputs();
        defaultDevice = QMediaDevices::defaultAudioOutput();
    }
};

MediaDevices::MediaDevices(QObject *parent) : QObject(parent), m_impl(std::make_unique<Impl>()) {}
MediaDevices::~MediaDevices() = default;
QVariantList MediaDevices::audioOutputs() const {
    m_impl->load();
    QVariantList result;
    result.reserve(m_impl->devices.size());
    for (const QAudioDevice &device : m_impl->devices) {
        result.append(QVariant::fromValue(device));
    }
    return result;
}
QVariant MediaDevices::defaultAudioOutput() const {
    m_impl->load();
    return QVariant::fromValue(m_impl->defaultDevice);
}
