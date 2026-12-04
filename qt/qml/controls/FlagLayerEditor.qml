pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import "../FlagUtils.js" as FlagUtils

ColumnLayout {
    id: root

    property var translator: null
    property var backend: null
    property string rendererId: ""
    property string resamplerId: ""
    property var descriptors: []
    property var entries: []
    property var fallbackEntries: []
    property string allowedScope: ""
    property bool showSliders: true
    property bool mobileLayout: false
    property string target: ""
    readonly property var pendingParses: new Map()
    property string editTarget: ""
    property int parseSerial: 0

    signal entriesEdited(var entries, string target)

    spacing: Theme.spacingSmall

    readonly property var scopedDescriptors: FlagUtils.filterDescriptorsByScope(root.descriptors, root.allowedScope)
    readonly property string formattedText: FlagUtils.formatEntries(root.entries)

    function tr(key, fallback) {
        if (!root.translator || typeof root.translator.tr !== "function")
            return fallback !== undefined ? fallback : key;
        const text = root.translator.tr(key);
        return (text === key && fallback !== undefined) ? fallback : text;
    }

    // 内蔵WORLDのフラグだけを訳す。リサンプラーの同じ名前のフラグは別の意味のことがある。
    function localizedFlagName(desc) {
        if (!desc)
            return "";
        const key = String(desc.flag || "");
        if (String(desc.source || "") === "builtin") {
            const translated = root.tr("flag." + key + ".name", "");
            if (translated.length)
                return translated;
        }
        return String(desc.name || key);
    }

    function emitEntries(entries, target) {
        root.pendingParses.delete(target);
        const scoped = root.allowedScope === "frame"
                ? FlagUtils.withoutPhraseFlags(entries, root.descriptors) : entries;
        root.entriesEdited(FlagUtils.normalizeEntries(scoped), target);
    }

    function commitRawText(rawText, target) {
        root.pendingParses.delete(target);
        const cleaned = FlagUtils.sanitizeFlags(rawText);
        if (cleaned === root.formattedText && target === root.target)
            return;
        if (!cleaned.length) {
            root.emitEntries([], target);
            return;
        }
        const parsed = FlagUtils.parseWithBackend(root.backend, cleaned, root.rendererId, root.resamplerId);
        if (parsed.async && root.backend && typeof root.backend.parseFlagsAsync === "function") {
            root.parseSerial += 1;
            const reqId = "flag-parse-" + root.objectName + "-" + root.parseSerial + "-" + Date.now();
            root.pendingParses.set(target, reqId);
            root.backend.parseFlagsAsync(reqId, cleaned, root.rendererId, root.resamplerId);
            return;
        }
        if (!parsed.error)
            root.emitEntries(parsed.entries, target);
    }

    function finishEditing(text) {
        const target = root.editTarget.length ? root.editTarget : root.target;
        root.editTarget = "";
        root.commitRawText(text, target);
    }

    function toggleInherited(descriptor) {
        return FlagUtils.findEntry(root.fallbackEntries, descriptor) !== null
                && FlagUtils.findEntry(root.entries, descriptor) === null;
    }

    Connections {
        target: root.backend || null
        ignoreUnknownSignals: true
        function onFlagsParsed(requestId, result) {
            for (const [target, pendingId] of root.pendingParses) {
                if (requestId !== pendingId)
                    continue;
                root.pendingParses.delete(target);
                if (result && !result._error)
                    root.emitEntries(result.entries || [], target);
                break;
            }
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
                if (!root.editTarget.length)
                    root.editTarget = root.target;
                root.pendingParses.delete(root.editTarget);
                const cleaned = FlagUtils.sanitizeFlags(text);
                if (cleaned !== text) {
                    const pos = cursorPosition;
                    text = cleaned;
                    cursorPosition = Math.min(pos, cleaned.length);
                }
                if (!cleaned.endsWith("+") && !cleaned.endsWith("-") && root.editTarget === root.target)
                    root.commitRawText(cleaned, root.target);
            }
            onEditingFinished: {
                if (root.editTarget.length)
                    root.finishEditing(text);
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
            onResetRequested: root.emitEntries([], root.target)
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
                    onMoved: root.emitEntries(
                            FlagUtils.setNumerical(root.entries, flagRow.modelData, value, root.fallbackEntries), root.target)
                    onResetRequested: root.emitEntries(
                            FlagUtils.removeFlag(root.entries, flagRow.modelData), root.target)
                }
                Binding {
                    target: flagSlider
                    property: "value"
                    value: Number(flagRow.currentValue)
                    when: flagRow.flagType === "numerical" && !flagSlider.pressed
                    restoreMode: Binding.RestoreNone
                }

                // 値のないフラグは「付けない」と書けないので、発話で付けたものはユニットで外せない。
                CheckBox {
                    visible: flagRow.flagType === "toggle"
                    enabled: !root.toggleInherited(flagRow.modelData)
                    Layout.fillWidth: true
                    text: flagRow.flagLabel + " (" + flagRow.flagKey + ")"
                    font.pixelSize: Theme.fontSmall
                    checked: !!flagRow.currentValue
                    onToggled: root.emitEntries(
                            FlagUtils.setToggle(root.entries, flagRow.modelData, checked, root.fallbackEntries), root.target)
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
                        onActivated: root.emitEntries(
                                FlagUtils.setOption(root.entries, flagRow.modelData, currentIndex, root.fallbackEntries), root.target)
                    }
                }
            }
        }
    }
}
