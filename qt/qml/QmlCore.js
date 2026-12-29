// QMLとテストで共有する純関数。QML JSのimportに依存せず、必要な値は引数で受け取る。
function decodeSequence(json) {
    if (!json || !json.length)
        return [];
    try {
        const value = JSON.parse(json);
        return Array.isArray(value) ? value : [];
    } catch (error) {
        return [];
    }
}

function copySequence(sequence) {
    const result = [];
    if (!sequence)
        return result;
    const size = sequence.length !== undefined ? sequence.length : sequence.count;
    for (let index = 0; index < size; ++index)
        result.push(sequence.get ? sequence.get(index) : sequence[index]);
    return result;
}

function currentUtterance(utterances, selectedIndex) {
    return utterances.count
            ? utterances.get(Math.max(0, Math.min(selectedIndex, utterances.count - 1))) : null;
}

function utteranceIndex(utterances, id) {
    for (let i = 0; i < utterances.count; ++i)
        if (utterances.get(i).utteranceId === id)
            return i;
    return -1;
}

function standardVoicebankIndex(voices) {
    for (let index = 0; index < voices.length; ++index) {
        const voice = voices[index];
        if (String(voice.id || "").indexOf("足立レイ") === 0 || String(voice.name || "").indexOf("足立レイ") >= 0)
            return index;
    }
    return voices.length ? 0 : -1;
}

function defaultModelId(models, configured) {
    const id = String(configured || "");
    if (id === "none" || !models.length)
        return "none";
    return models.some(model => model.id === id) ? id : String(models[0].id);
}

const settingRanges = {
    mora_duration_ms: {min: 20, max: 1000},
    pause_duration_ms: {min: 0, max: 3000},
    leading_preutterance_ms: {min: 0, max: 300},
    intonation_strength: {min: 0, max: 8}
};

function settingRange(id) {
    return settingRanges[id];
}

function settingRangesMatch(definitions) {
    return Object.keys(settingRanges).every(id => Array.from(definitions).some(
            setting => setting.id === id && setting.min === settingRanges[id].min
                    && setting.max === settingRanges[id].max));
}

// normalizeLanguageは、言語コードを比較用の形へそろえる。未指定は日本語として扱う。
function normalizeLanguage(language) {
    let value = String(language === undefined || language === null ? "" : language).trim().toLowerCase();
    if (!value.length)
        return "ja";
    const separator = value.search(/[-_]/);
    if (separator > 0)
        value = value.slice(0, separator);
    if (value === "cmn")
        return "zh";
    return value;
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {decodeSequence, copySequence, currentUtterance, utteranceIndex, defaultModelId,
                      standardVoicebankIndex, settingRange, normalizeLanguage};
