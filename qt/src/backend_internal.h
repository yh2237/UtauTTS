#pragma once

#include <QString>
#include <QVariant>

#include <memory>

class QSettings;

QString portableSettingsPath();
QVariant portableSettingValue(const QString &key, const QVariant &defaultValue = {});
std::unique_ptr<QSettings> createPortableSettings();
