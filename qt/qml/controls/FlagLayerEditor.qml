pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../FlagUtils.js" as FlagUtils

ColumnLayout {
    id: root

    property var translator: null
    property var backend: null
    property string rendererId: "world"
    property string resamplerId: ""
    property var descriptors: []
    property var entries: []
    property var fallbackEntries: []
    property string allowedScope: ""
    property bool showSliders: true
    property bool mobileLayout: false
    property string pendingParseRequestId: ""
    property int parseSerial: 0

    signal entriesEdited(var entries)

    spacing: Theme.spacingSmall

    readonly property var scopedDescriptors: FlagUtils.filterDescriptorsByScope(root.descriptors, root.allowedScope)
    readonly property string formattedText: FlagUtils.formatEntries(root.entries)

    function tr(key, fallback) {
        if (!root.translator || typeof root.translator.tr !== "function")
            return fallback !== undefined ? fallback : key;
        const text = root.translator.tr(key);
        return (text === key && fallback !== undefined) ? fallback : text;
    }

    function localizedFlagName(desc) {
        if (!desc)
            return "";
        const key = String(desc.flag || "");
        const translated = root.tr("flag." + key + ".name", "");
        if (translated.length)
            return translated;
        return String(desc.name || key);
    }

    function commitRawText(rawText) {
        const cleaned = FlagUtils.sanitizeFlags(rawText);
        if (!cleaned.length) {
            root.entriesEdited([]);
            return;
        }
        const parsed = FlagUtils.parseWithBackend(root.backend, cleaned, root.rendererId, root.resamplerId);
        if (parsed.async && root.backend && typeof root.backend.parseFlagsAsync === "function") {
            root.parseSerial += 1;
            const reqId = "flag-parse-" + root.parseSerial;
            root.pendingParseRequestId = reqId;
            root.backend.parseFlagsAsync(reqId, cleaned, root.rendererId, root.resamplerId);
            return;
        }
        if (!parsed.error)
            root.entriesEdited(parsed.entries);
    }

    Connections {
        target: root.backend || null
        ignoreUnknownSignals: true
        function onFlagsParsed(requestId, result) {
            if (requestId !== root.pendingParseRequestId)
                return;
            root.pendingParseRequestId = "";
            if (result && !result._error)
                root.entriesEdited(FlagUtils.normalizeEntries(result.entries || []));
        }
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: Theme.spacingSmall

        TextField {
            id: flagsInput
            objectName: "flagsInput"
            Layout.fillWidth: true
            placeholderText: root.tr("main.param.flagsPlaceholder", "e.g. g-5B60Mt+15")
            font.pixelSize: root.mobileLayout ? Theme.fontMobileBody : Qt.application.font.pixelSize
            onTextEdited: {
                const cleaned = FlagUtils.sanitizeFlags(text);
                if (cleaned !== text) {
                    const pos = cursorPosition;
                    text = cleaned;
                    cursorPosition = Math.min(pos, cleaned.length);
                }
                if (!cleaned.endsWith("+") && !cleaned.endsWith("-"))
                    root.commitRawText(cleaned);
            }
            onEditingFinished: {
                root.commitRawText(text);
                text = root.formattedText;
            }
            onAccepted: {
                root.commitRawText(text);
                text = root.formattedText;
            }
        }
        Binding {
            target: flagsInput
            property: "text"
            value: root.formattedText
            when: !flagsInput.activeFocus
            restoreMode: Binding.RestoreNone
        }
        SettingsResetButton {
            translator: root.translator
            enabled: root.entries.length > 0
            onResetRequested: root.entriesEdited([])
        }
    }

    // ダブルクリックで初期値へ戻す。
    ColumnLayout {
        Layout.fillWidth: true
        Layout.topMargin: Theme.spacingXSmall
        spacing: Theme.spacingSmall
        visible: root.showSliders && root.scopedDescriptors.length > 0

        Repeater {
            model: root.scopedDescriptors
            delegate: ColumnLayout {
                id: flagRow
                required property var modelData
                readonly property string flagKey: String(modelData.flag || "")
                readonly property string flagType: String(modelData.type || "numerical")
                readonly property string flagLabel: root.localizedFlagName(modelData)
                readonly property real flagMin: modelData.min !== undefined ? Number(modelData.min) : -100
                readonly property real flagMax: modelData.max !== undefined ? Number(modelData.max) : 100
                readonly property var currentValue: FlagUtils.valueFor(root.entries, modelData, root.fallbackEntries)
                readonly property bool modified: FlagUtils.isModified(root.entries, modelData, root.fallbackEntries)

                Layout.fillWidth: true
                spacing: 2

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 4
                    visible: flagRow.flagType === "numerical"

                    Label {
                        text: flagRow.flagLabel + " (" + flagRow.flagKey + ")"
                        font.pixelSize: Theme.fontSmall
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }
                    Label {
                        text: String(Math.round(flagSlider.value))
                        font.pixelSize: Theme.fontSmall
                        horizontalAlignment: Text.AlignRight
                        Layout.minimumWidth: 28
                    }
                }
                ParameterSlider {
                    id: flagSlider
                    visible: flagRow.flagType === "numerical"
                    Layout.fillWidth: true
                    Layout.preferredHeight: root.mobileLayout ? 36 : implicitHeight
                    from: flagRow.flagMin
                    to: flagRow.flagMax
                    stepSize: (flagRow.flagMax - flagRow.flagMin) >= 1000 ? 10 : 1
                    onMoved: root.entriesEdited(
                            FlagUtils.setNumerical(root.entries, flagRow.modelData, value, root.fallbackEntries))
                    onResetRequested: root.entriesEdited(
                            FlagUtils.removeFlag(root.entries, flagRow.modelData))
                }
                Binding {
                    target: flagSlider
                    property: "value"
                    value: Number(flagRow.currentValue)
                    when: flagRow.flagType === "numerical" && !flagSlider.pressed
                    restoreMode: Binding.RestoreNone
                }

                CheckBox {
                    visible: flagRow.flagType === "toggle"
                    Layout.fillWidth: true
                    text: flagRow.flagLabel + " (" + flagRow.flagKey + ")"
                    font.pixelSize: Theme.fontSmall
                    checked: !!flagRow.currentValue
                    onToggled: root.entriesEdited(
                            FlagUtils.setToggle(root.entries, flagRow.modelData, checked, root.fallbackEntries))
                }

                RowLayout {
                    Layout.fillWidth: true
                    visible: flagRow.flagType === "options"
                    spacing: 4
                    Label {
                        text: flagRow.flagLabel + " (" + flagRow.flagKey + ")"
                        font.pixelSize: Theme.fontSmall
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }
                    ComboBox {
                        Layout.preferredWidth: 108
                        model: flagRow.modelData.options || []
                        currentIndex: Number(flagRow.currentValue)
                        onActivated: root.entriesEdited(
                                FlagUtils.setOption(root.entries, flagRow.modelData, currentIndex, root.fallbackEntries))
                    }
                }
            }
        }
    }
}
