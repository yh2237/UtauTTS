#include "fusionstyle.h"

#include <QAbstractSpinBox>
#include <QCoreApplication>
#include <QProxyStyle>
#include <QQuickItem>
#include <QStyle>
#include <QStyleFactory>
#include <QStyleOption>

namespace {
bool touchMetrics = false;

class TouchStyle final : public QProxyStyle {
public:
    using QProxyStyle::QProxyStyle;

    static constexpr int touchTarget = 48;

    int pixelMetric(PixelMetric metric, const QStyleOption *option, const QWidget *widget) const override {
        switch (metric) {
        case PM_ScrollBarExtent:
        case PM_SplitterWidth:
            return 16;
        case PM_ScrollBarSliderMin:
            return touchTarget;
        case PM_SliderThickness:
        case PM_SliderLength:
            return 20;
        case PM_IndicatorWidth:
        case PM_IndicatorHeight:
            return 18;
        case PM_ExclusiveIndicatorWidth:
        case PM_ExclusiveIndicatorHeight:
            return 20;
        default:
            return QProxyStyle::pixelMetric(metric, option, widget);
        }
    }

    QRect subControlRect(ComplexControl control, const QStyleOptionComplex *option,
                         SubControl subControl, const QWidget *widget) const override {
        const auto *spinBox = qstyleoption_cast<const QStyleOptionSpinBox *>(option);
        if (control != CC_SpinBox || !spinBox || spinBox->buttonSymbols == QAbstractSpinBox::NoButtons)
            return QProxyStyle::subControlRect(control, option, subControl, widget);
        const int frame = spinBox->frame ? 3 : 0;
        const int center = spinBox->rect.height() / 2;
        const int x = spinBox->rect.width() - frame - touchTarget + 2;
        QRect rect;
        switch (subControl) {
        case SC_SpinBoxUp:
            rect = QRect(x, frame, touchTarget, center - frame);
            break;
        case SC_SpinBoxDown:
            rect = QRect(x, center, touchTarget, spinBox->rect.bottom() - center - frame + 1);
            break;
        case SC_SpinBoxEditField:
            rect = QRect(frame, frame, x - frame - qMax(frame - 1, 0), spinBox->rect.height() - 2 * frame);
            break;
        default:
            return QProxyStyle::subControlRect(control, option, subControl, widget);
        }
        return visualRect(spinBox->direction, spinBox->rect, rect);
    }
};

struct Role {
    const char *name;
    QPalette::ColorRole role;
};

constexpr Role roles[] = {
    {"window", QPalette::Window},
    {"windowText", QPalette::WindowText},
    {"base", QPalette::Base},
    {"alternateBase", QPalette::AlternateBase},
    {"text", QPalette::Text},
    {"button", QPalette::Button},
    {"buttonText", QPalette::ButtonText},
    {"brightText", QPalette::BrightText},
    {"light", QPalette::Light},
    {"midlight", QPalette::Midlight},
    {"mid", QPalette::Mid},
    {"dark", QPalette::Dark},
    {"shadow", QPalette::Shadow},
    {"highlight", QPalette::Highlight},
    {"highlightedText", QPalette::HighlightedText},
    {"placeholderText", QPalette::PlaceholderText},
    {"toolTipBase", QPalette::ToolTipBase},
    {"toolTipText", QPalette::ToolTipText},
    {"link", QPalette::Link},
    {"linkVisited", QPalette::LinkVisited},
};

void copyGroup(const QObject *group, QPalette::ColorGroup target, QPalette &palette) {
    if (!group)
        return;
    for (const Role &role : roles) {
        const QVariant value = group->property(role.name);
        if (value.canConvert<QColor>())
            palette.setColor(target, role.role, value.value<QColor>());
    }
}
}

namespace FusionStyle {
void setTouch(bool touch) {
    touchMetrics = touch;
}

QStyle *style() {
    static QStyle *fusion = [] {
        QStyle *created = QStyleFactory::create(QStringLiteral("Fusion"));
        if (touchMetrics)
            created = new TouchStyle(created);
        created->setParent(QCoreApplication::instance());
        return created;
    }();
    return fusion;
}

QPalette palette(const QQuickItem *item) {
    QPalette result = style()->standardPalette();
    const auto *source = item ? item->property("palette").value<QObject *>() : nullptr;
    if (!source)
        return result;
    copyGroup(source->property("active").value<QObject *>(), QPalette::Active, result);
    copyGroup(source->property("inactive").value<QObject *>(), QPalette::Inactive, result);
    copyGroup(source->property("disabled").value<QObject *>(), QPalette::Disabled, result);
    return result;
}
}
