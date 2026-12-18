#pragma once

#include <QString>
#include <QVariant>

QString portableSettingsPath();
QVariant portableSettingValue(const QString &key, const QVariant &defaultValue = {});
