import QtQml

QtObject {
    required property var definition
    required property SettingsDraft draft
    readonly property string key: String(definition.id)
    readonly property string kind: String(definition.type || "integer")
    readonly property string label: draft.translator.tr(definition.label || key)
    readonly property var current: draft.setting(key, definition.default)
    readonly property int factor: kind === "number" ? 100 : 1
    readonly property int minimum: Math.round(Number(definition.min ?? 0) * factor)
    readonly property int maximum: Math.round(Number(definition.max ?? (factor === 100 ? 1 : 100)) * factor)
    readonly property int step: Math.max(1, Math.round(Number(definition.step ?? 1) * factor))
    readonly property int scaled: Math.round(Number(current) * factor)
    readonly property var options: Array.from(definition.options || []).map(option => ({
        value: String(option.value),
        label: draft.translator.tr(option.label || option.value)
    }))

    function format(value) {
        return kind === "number" ? (value / factor).toFixed(2) : String(value);
    }

    function parse(text) {
        const value = kind === "number" ? parseFloat(text) : parseInt(text);
        return isNaN(value) ? 0 : Math.round(value * factor);
    }

    function set(value) { draft.setSetting(key, value); }
    function reset() { set(definition.default); }
}
