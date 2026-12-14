#include "platform/media.h"

#include <QAudioDevice>
#include <QAudioFormat>
#include <QAudioSink>
#include <QBuffer>
#include <QElapsedTimer>
#include <QFile>
#include <QMediaDevices>
#include <QPointer>
#include <QTimer>
#include <QtEndian>
#include <algorithm>
#include <cmath>
#include <cstring>
#include <limits>

struct MediaOutput::Impl {
    qreal volume = 1.0;
    bool muted = false;
    QAudioDevice device;
};

MediaOutput::MediaOutput(QObject *parent) : QObject(parent), m_impl(std::make_unique<Impl>()) {}
MediaOutput::~MediaOutput() = default;
qreal MediaOutput::volume() const { return m_impl->volume; }
void MediaOutput::setVolume(qreal value) {
    if (m_impl->volume == value)
        return;
    m_impl->volume = value;
    emit volumeChanged();
}
bool MediaOutput::muted() const { return m_impl->muted; }
void MediaOutput::setMuted(bool value) {
    if (m_impl->muted == value)
        return;
    m_impl->muted = value;
    emit mutedChanged();
}
QVariant MediaOutput::device() const { return QVariant::fromValue(m_impl->device); }
void MediaOutput::setDevice(const QVariant &value) {
    if (!value.canConvert<QAudioDevice>())
        return;
    const QAudioDevice device = value.value<QAudioDevice>();
    if (m_impl->device == device)
        return;
    m_impl->device = device;
    emit deviceChanged();
}
void *MediaOutput::nativeHandle() const { return nullptr; }

namespace {

constexpr int ResourceError = 1;
constexpr int FormatError = 2;

struct PcmAudio {
    QAudioFormat format;
    QByteArray samples;
};

bool decodeWav(const QByteArray &file, PcmAudio *audio, QString *error) {
    if (file.size() < 12 || !file.startsWith("RIFF") || file.mid(8, 4) != "WAVE") {
        *error = QStringLiteral("The file is not a WAV file.");
        return false;
    }
    quint16 formatTag = 0;
    quint16 channels = 0;
    quint16 blockAlign = 0;
    quint16 bits = 0;
    quint32 sampleRate = 0;
    const char *data = nullptr;
    qsizetype dataSize = 0;
    bool hasFormat = false;
    for (qsizetype offset = 12; offset + 8 <= file.size();) {
        const char *chunk = file.constData() + offset;
        const quint32 size = qFromLittleEndian<quint32>(chunk + 4);
        const qsizetype body = offset + 8;
        const qsizetype available = std::min<qsizetype>(size, file.size() - body);
        if (std::memcmp(chunk, "fmt ", 4) == 0 && available >= 16) {
            const char *format = chunk + 8;
            formatTag = qFromLittleEndian<quint16>(format);
            channels = qFromLittleEndian<quint16>(format + 2);
            sampleRate = qFromLittleEndian<quint32>(format + 4);
            blockAlign = qFromLittleEndian<quint16>(format + 12);
            bits = qFromLittleEndian<quint16>(format + 14);
            if (formatTag == 0xFFFE && available >= 26)
                formatTag = qFromLittleEndian<quint16>(format + 24);
            hasFormat = true;
        } else if (std::memcmp(chunk, "data", 4) == 0) {
            data = chunk + 8;
            dataSize = available;
            break;
        }
        offset = body + qsizetype(size) + (size & 1);
    }
    const bool integer = formatTag == 1 && (bits == 8 || bits == 16 || bits == 24 || bits == 32);
    const bool floating = formatTag == 3 && bits == 32;
    if (!hasFormat || !data || channels == 0 || sampleRate == 0 || (!integer && !floating)
        || blockAlign != channels * (bits / 8)) {
        *error = QStringLiteral("The WAV format is not supported.");
        return false;
    }

    const int sampleBytes = bits / 8;
    const qsizetype count = dataSize / blockAlign * channels;
    audio->samples.resize(count * qsizetype(sizeof(qint16)));
    auto *out = reinterpret_cast<qint16 *>(audio->samples.data());
    const char *in = data;
    for (qsizetype i = 0; i < count; ++i, in += sampleBytes) {
        if (floating) {
            const quint32 raw = qFromLittleEndian<quint32>(in);
            float value;
            std::memcpy(&value, &raw, sizeof value);
            out[i] = std::isfinite(value)
                    ? qint16(std::lround(std::clamp(value, -1.0f, 1.0f) * 32767.0f))
                    : qint16(0);
        } else if (sampleBytes == 1) {
            out[i] = qint16((int(quint8(in[0])) - 128) * 256);
        } else {
            out[i] = qFromLittleEndian<qint16>(in + sampleBytes - 2);
        }
    }
    audio->format.setSampleFormat(QAudioFormat::Int16);
    audio->format.setChannelCount(channels);
    audio->format.setSampleRate(int(sampleRate));
    return true;
}

}

struct MediaPlayer::Impl {
    MediaPlayer *owner = nullptr;
    QUrl source;
    QPointer<QObject> audioOutputObject;
    PcmAudio audio;
    QBuffer buffer;
    std::unique_ptr<QAudioSink> sink;
    QTimer ticker;
    QElapsedTimer drainClock;
    qint64 drainMs = -1;
    qint64 startMs = 0;
    qint64 positionMs = 0;
    qint64 durationMs = 0;
    int generation = 0;
    int playbackState = MediaPlayer::StoppedState;
    int mediaStatus = MediaPlayer::NoMedia;
    QString error;

    explicit Impl(MediaPlayer *player) : owner(player) {
        ticker.setInterval(30);
        QObject::connect(&ticker, &QTimer::timeout, owner, [this] { tick(); });
    }

    QAudioDevice outputDevice() const {
        if (auto *output = qobject_cast<MediaOutput *>(audioOutputObject.data())) {
            const QAudioDevice device = output->device().value<QAudioDevice>();
            if (!device.isNull())
                return device;
        }
        return QMediaDevices::defaultAudioOutput();
    }

    void applyVolume() {
        if (!sink)
            return;
        auto *output = qobject_cast<MediaOutput *>(audioOutputObject.data());
        sink->setVolume(!output ? 1.0 : output->muted() ? 0.0 : output->volume());
    }

    qint64 sinkPositionMs() const {
        return std::min(durationMs, startMs + sink->processedUSecs() / 1000);
    }

    void releaseSink() {
        ++generation;
        ticker.stop();
        drainMs = -1;
        if (!sink)
            return;
        QObject::disconnect(sink.get(), nullptr, owner, nullptr);
        sink->stop();
        sink.reset();
    }

    void setPlaybackState(int state) {
        if (playbackState == state)
            return;
        playbackState = state;
        emit owner->playbackStateChanged();
    }

    void setMediaStatus(int status) {
        if (mediaStatus == status)
            return;
        mediaStatus = status;
        emit owner->mediaStatusChanged();
    }

    void setPositionMs(qint64 value) {
        if (positionMs == value)
            return;
        positionMs = value;
        emit owner->positionChanged();
    }

    void startAt(qint64 ms) {
        releaseSink();
        sink = std::make_unique<QAudioSink>(outputDevice(), audio.format);
        applyVolume();
        const int current = generation;
        QObject::connect(sink.get(), &QAudioSink::stateChanged, owner, [this, current](QAudio::State state) {
            if (current != generation)
                return;
            if (state == QAudio::IdleState && buffer.atEnd() && drainMs < 0) {
                drainMs = durationMs - sinkPositionMs() + 50;
                drainClock.start();
            } else if (state == QAudio::StoppedState && sink->error() != QAudio::NoError) {
                QMetaObject::invokeMethod(owner, [this, current] {
                    if (current == generation)
                        fail();
                }, Qt::QueuedConnection);
            }
        });
        buffer.seek(audio.format.bytesForDuration(ms * 1000));
        startMs = ms;
        setPositionMs(ms);
        sink->start(&buffer);
        if (sink->error() != QAudio::NoError) {
            fail();
            return;
        }
        ticker.start();
    }

    void tick() {
        if (!sink)
            return;
        setPositionMs(sinkPositionMs());
        if (drainMs >= 0 && (positionMs >= durationMs || drainClock.elapsed() >= drainMs))
            finish();
    }

    void finish() {
        releaseSink();
        setPositionMs(durationMs);
        setPlaybackState(MediaPlayer::StoppedState);
        setMediaStatus(MediaPlayer::EndOfMedia);
    }

    void fail() {
        releaseSink();
        setPlaybackState(MediaPlayer::StoppedState);
        error = QStringLiteral("The audio output device could not be opened.");
        emit owner->errorOccurred(ResourceError, error);
    }
};

MediaPlayer::MediaPlayer(QObject *parent) : QObject(parent), m_impl(std::make_unique<Impl>(this)) {}
MediaPlayer::~MediaPlayer() { m_impl->releaseSink(); }

QUrl MediaPlayer::source() const { return m_impl->source; }
void MediaPlayer::setSource(const QUrl &value) {
    Impl &d = *m_impl;
    if (d.source == value)
        return;
    d.releaseSink();
    d.buffer.close();
    d.source = value;
    d.audio = {};
    d.error.clear();
    const qint64 previousDuration = d.durationMs;
    d.durationMs = 0;
    d.startMs = 0;

    int status = NoMedia;
    int errorCode = 0;
    QString error;
    if (!value.isEmpty()) {
        QFile file(value.toLocalFile());
        if (!value.isLocalFile() || !file.open(QIODevice::ReadOnly)) {
            errorCode = ResourceError;
            error = value.isLocalFile() ? file.errorString() : QStringLiteral("Only local files can be played.");
        } else if (!decodeWav(file.readAll(), &d.audio, &error)) {
            errorCode = FormatError;
        } else {
            d.buffer.setData(d.audio.samples);
            d.buffer.open(QIODevice::ReadOnly);
            d.durationMs = d.audio.format.durationForBytes(qint32(std::min<qsizetype>(
                    d.audio.samples.size(), std::numeric_limits<qint32>::max()))) / 1000;
        }
        status = errorCode ? InvalidMedia : LoadedMedia;
    }

    emit sourceChanged();
    d.setPlaybackState(StoppedState);
    if (previousDuration != d.durationMs)
        emit durationChanged();
    d.setPositionMs(0);
    if (status != NoMedia)
        d.setMediaStatus(LoadingMedia);
    d.setMediaStatus(status);
    if (errorCode) {
        d.error = error;
        emit errorOccurred(errorCode, error);
    }
}

QObject *MediaPlayer::audioOutput() const { return m_impl->audioOutputObject.data(); }
void MediaPlayer::setAudioOutput(QObject *value) {
    Impl &d = *m_impl;
    if (d.audioOutputObject)
        disconnect(d.audioOutputObject.data(), nullptr, this, nullptr);
    d.audioOutputObject = value;
    if (auto *output = qobject_cast<MediaOutput *>(value)) {
        connect(output, &MediaOutput::volumeChanged, this, [this] { m_impl->applyVolume(); });
        connect(output, &MediaOutput::mutedChanged, this, [this] { m_impl->applyVolume(); });
        connect(output, &MediaOutput::deviceChanged, this, [this] {
            Impl &impl = *m_impl;
            if (impl.playbackState == PlayingState && impl.sink)
                impl.startAt(impl.sinkPositionMs());
            else if (impl.sink)
                impl.releaseSink();
        });
    }
    d.applyVolume();
    emit audioOutputChanged();
}

int MediaPlayer::playbackState() const { return m_impl->playbackState; }
int MediaPlayer::mediaStatus() const { return m_impl->mediaStatus; }
QString MediaPlayer::errorString() const { return m_impl->error; }
qreal MediaPlayer::position() const { return static_cast<qreal>(m_impl->positionMs); }
void MediaPlayer::setPosition(qreal value) {
    Impl &d = *m_impl;
    if (d.mediaStatus == NoMedia || d.mediaStatus == InvalidMedia)
        return;
    const qint64 ms = std::clamp<qint64>(qint64(value), 0, d.durationMs);
    if (d.playbackState == PlayingState) {
        d.startAt(ms);
    } else {
        d.releaseSink();
        d.setPositionMs(ms);
    }
    if (d.mediaStatus == EndOfMedia)
        d.setMediaStatus(LoadedMedia);
}
qreal MediaPlayer::duration() const { return static_cast<qreal>(m_impl->durationMs); }

void MediaPlayer::play() {
    Impl &d = *m_impl;
    if (d.mediaStatus == NoMedia || d.mediaStatus == InvalidMedia || d.playbackState == PlayingState)
        return;
    if (d.playbackState == PausedState && d.sink) {
        d.sink->resume();
        if (d.drainMs >= 0)
            d.drainClock.start();
        d.ticker.start();
    } else {
        d.startAt(d.positionMs >= d.durationMs ? 0 : d.positionMs);
        if (!d.sink)
            return;
    }
    d.setPlaybackState(PlayingState);
    d.setMediaStatus(BufferedMedia);
}

void MediaPlayer::pause() {
    Impl &d = *m_impl;
    if (d.playbackState != PlayingState)
        return;
    if (d.sink) {
        d.setPositionMs(d.sinkPositionMs());
        d.sink->suspend();
        d.ticker.stop();
        if (d.drainMs >= 0)
            d.drainMs = std::max<qint64>(0, d.drainMs - d.drainClock.elapsed());
    }
    d.setPlaybackState(PausedState);
}

void MediaPlayer::stop() {
    Impl &d = *m_impl;
    d.releaseSink();
    d.setPositionMs(0);
    d.setPlaybackState(StoppedState);
    if (d.mediaStatus != NoMedia && d.mediaStatus != InvalidMedia)
        d.setMediaStatus(LoadedMedia);
}
