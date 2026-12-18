#pragma once

#include <QPalette>

class QQuickItem;
class QStyle;

namespace FusionStyle {
void setTouch(bool touch);
QStyle *style();
QPalette palette(const QQuickItem *item);
}
