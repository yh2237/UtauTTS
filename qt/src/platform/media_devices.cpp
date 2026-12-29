#include "platform/media.h"

#include <QAudioDevice>
#include <QMediaDevices>

struct MediaDevices::Impl {
    explicit Impl(MediaDevices *owner) : owner(owner) {}
    MediaDevices *owner;
    QList<QAudioDevice> devices;
    QAudioDevice defaultDevice;
    std::unique_ptr<QMediaDevices> monitor;
    void load() {
        if (monitor)
            return;
        monitor = std::make_unique<QMediaDevices>();
        QObject::connect(monitor.get(), &QMediaDevices::audioOutputsChanged, owner, [this] {
            read();
            emit owner->audioOutputsChanged();
        });
        read();
    }
    void read() {
        devices = QMediaDevices::audioOutputs();
        defaultDevice = QMediaDevices::defaultAudioOutput();
    }
};

MediaDevices::MediaDevices(QObject *parent) : QObject(parent), m_impl(std::make_unique<Impl>(this)) {}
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
