pragma ComponentBehavior: Bound

import QtQuick
import UtauTTS.Platform 1.0
import "MoraPositions.js" as MoraPositions
import "QmlCore.js" as QmlCore

QtObject {
    id: core
    required property var backend
    required property var translator
    readonly property string defaultLanguage: "ja"
    readonly property string waveformMethod: "waveform-synthesis"
    readonly property string referenceMethod: "reference-matching"

    function voicebankById(id) {
        for (let i = 0; i < core.backend.voicebanks.length; ++i)
            if (core.backend.voicebanks[i].id === id)
                return core.backend.voicebanks[i];
        return null;
    }

    function voicebankName(id) {
        const voice = core.voicebankById(id);
        return voice ? voice.name : core.translator.tr("main.voicebankNone");
    }

    function modelById(id) {
        for (let i = 0; i < core.backend.models.length; ++i)
            if (core.backend.models[i].id === id)
                return core.backend.models[i];
        return null;
    }

    function modelMatchesLanguage(model, language) {
        return !!model && QmlCore.normalizeLanguage(model.language)
                === QmlCore.normalizeLanguage(language);
    }

    // 既定の音源を選んでいなければ、同梱の足立レイを使う。版でフォルダ名が変わるので名前で探す。
    function standardVoicebank() {
        const voices = core.backend.voicebanks;
        for (let index = 0; index < voices.length; ++index) {
            const voice = voices[index];
            if (String(voice.id || "").indexOf("足立レイ") === 0 || String(voice.name || "").indexOf("足立レイ") >= 0)
                return voice;
        }
        return voices.length ? voices[0] : null;
    }

    function defaultVoicebank() {
        const configured = String(core.backend.defaultVoicebankId || "");
        const selected = configured.length ? core.voicebankById(configured) : null;
        return selected || core.standardVoicebank();
    }

    // 保存済みのプロジェクトには、同梱から外したモデルのIDが残りうる。
    // 読み替えはここで行い、コアには今のIDだけを渡す。
    function normalizeModelId(id, language) {
        const value = String(id === undefined || id === null ? "" : id);
        const retired = core.backend.retiredModels || {};
        const migrated = retired[value] !== undefined ? String(retired[value]) : value;
        if (migrated === "" || migrated === "none")
            return "none";
        const model = core.modelById(migrated);
        if (model && core.modelMatchesLanguage(model, language))
            return migrated;
        return core.defaultModelIdForLanguage(language);
    }

    function modelsForLanguage(language) {
        const target = QmlCore.normalizeLanguage(language);
        return Array.from(core.backend.models || []).filter(
                    model => !!model && QmlCore.normalizeLanguage(model.language) === target);
    }

    function defaultModelIdForLanguage(language) {
        return QmlCore.defaultModelId(core.modelsForLanguage(language), core.backend.defaultModelId);
    }

    function normalizeAliasPolicy(value) {
        let policy = String(value || "auto");
        if (policy === "cvvc-enhanced")
            policy = "cvvc-prefer";
        return ["auto", "vcv-prefer", "cvvc-prefer", "cv-only"].indexOf(policy) >= 0 ? policy : "auto";
    }

    function aliasPolicyOptions() {
        return [
            { id: "auto", display_name: core.translator.tr("main.aliasPolicy.auto") },
            { id: "vcv-prefer", display_name: core.translator.tr("main.aliasPolicy.vcvPrefer") },
            { id: "cvvc-prefer", display_name: core.translator.tr("main.aliasPolicy.cvvcPrefer") },
            { id: "cv-only", display_name: core.translator.tr("main.aliasPolicy.cvOnly") }
        ];
    }

    function rendererOptions() {
        const list = core.backend.renderers || [];
        return Array.from(list).map(info => info && info.deprecated
                ? Object.assign({}, info, {
                    display_name: core.translator.tr("main.param.deprecatedRenderer", info.display_name)
                })
                : info);
    }

    function availableRendererOptions() {
        return core.rendererOptions().filter(r => r && r.available !== false
                && (Platform.hasExternalTools || !r.uses_tools));
    }

    function missingLabel(id) {
        const suffix = core.translator && typeof core.translator.tr === "function"
                ? core.translator.tr("main.param.missing") : "missing";
        return id + " (" + suffix + ")";
    }

    // 保存された値が空なら既定（一覧の先頭）を指す。
    function rendererInfoById(value) {
        const options = core.rendererOptions();
        const id = String(value || "").trim().toLowerCase();
        if (!id.length)
            return options.length ? options[0] : null;
        for (let i = 0; i < options.length; ++i) {
            if (String(options[i].id || "").toLowerCase() === id)
                return options[i];
        }
        return null;
    }

    function rendererAvailable(value) {
        const info = core.rendererInfoById(value);
        return info ? info.available !== false
                      && (Platform.hasExternalTools || !info.uses_tools) : false;
    }

    function rendererUsesTools(value) {
        const info = core.rendererInfoById(value);
        return !!(info && info.uses_tools);
    }

    // 画面で選ぶ値。見つからない保存値はそのまま残す。
    function normalizeRenderer(value) {
        const id = String(value || "").trim();
        const info = core.rendererInfoById(id);
        if (info)
            return String(info.id);
        return id;
    }

    // 合成に渡す値。使えないレンダラーは空（既定）にする。
    function effectiveRenderer(value) {
        const id = String(value || "").trim();
        return id.length && core.rendererAvailable(id) ? core.normalizeRenderer(id) : "";
    }

    function rendererOptionsFor(selectedId) {
        const list = core.availableRendererOptions().slice();
        const id = core.normalizeRenderer(selectedId);
        if (id.length && !core.rendererAvailable(id)) {
            const info = core.rendererInfoById(id);
            list.unshift({
                id: id,
                display_name: core.missingLabel(info ? String(info.display_name || id) : id),
                available: false,
                missing: true,
                flags: []
            });
        }
        return list;
    }

    function toolOptions(tool, selectedId) {
        const list = Array.from((tool === "resampler" ? core.backend.resamplers : core.backend.wavtools) || []);
        if (selectedId && !list.some(entry => entry.id === selectedId))
            list.unshift({id: selectedId, display_name: core.missingLabel(selectedId), missing: true, flags: []});
        return list;
    }

    function activeFlagDescriptors(rendererId, resamplerId) {
        const info = core.rendererInfoById(rendererId);
        if (!info)
            return [];
        if (!info.uses_tools)
            return info.flags || [];
        const list = core.backend.resamplers || [];
        const selected = resamplerId ? list.find(entry => entry.id === resamplerId) : list[0];
        return selected ? selected.flags || [] : [];
    }

    function fileNamePart(value, fallback) {
        let result = String(value === undefined || value === null ? "" : value)
                .replace(/[<>:"\/\\|?*\x00-\x1F]/g, " ")
                .replace(/\s+/g, " ")
                .trim();
        while (result.endsWith(".") || result.endsWith(" "))
            result = result.slice(0, -1).trim();
        return result || fallback;
    }

    function audioFileName(item) {
        const voice = core.fileNamePart(core.voicebankName(item.voicebankId), "voicebank");
        const text = core.fileNamePart(item.content, "utterance-" + item.utteranceId);
        return voice + "_" + text + ".wav";
    }

    function dragAudioFileName(item, index) {
        const number = ("000" + String(index + 1)).slice(-3);
        return number + "_" + core.audioFileName(item);
    }

    function languages() {
        return Array.from(core.backend.languages || []);
    }

    function languageMethods(language) {
        return Array.from(core.languages().find(entry => entry.id === language)?.methods || []);
    }

    function languagePhonemizers(language) {
        return Array.from(core.languages().find(entry => entry.id === language)?.phonemizers || []);
    }

    function idLabel(prefix, id) {
        const key = prefix + id.replace(/-(.)/g, (match, letter) => letter.toUpperCase());
        const text = core.translator.tr(key);
        return text === key ? id : text;
    }

    function defaultPhonemizer(language) {
        return String(core.languagePhonemizers(language)[0] || "");
    }

    function referenceLanguages() {
        const provided = Array.from(core.backend.referenceProviders || []).map(provider => provider.language);
        return core.languages().map(language => language.id).filter(
                    id => provided.indexOf(id) >= 0
                          && core.languageMethods(id).indexOf(core.referenceMethod) >= 0);
    }

    function methodAvailable(method, language) {
        return method !== core.referenceMethod || core.referenceLanguages().indexOf(language) >= 0;
    }

    function defaultMethod(language, voicebankId) {
        const target = QmlCore.normalizeLanguage(language);
        const voice = core.voicebankById(voicebankId || "");
        const recorded = QmlCore.normalizeLanguage((voice || {}).suggested_language || target);
        if (recorded !== target && core.referenceLanguages().indexOf(target) >= 0)
            return core.referenceMethod;
        return String(core.languageMethods(target)[0] || "");
    }

    // 保存済みのプロジェクトには古い識別子が入っているため、今の名前へ直す。
    function normalizeMethod(method, language) {
        const value = method === "reference" ? core.referenceMethod : String(method || "");
        const methods = core.languageMethods(language);
        if (!methods.length)
            return value;
        if (methods.indexOf(value) >= 0 && core.methodAvailable(value, language))
            return value;
        const available = methods.find(candidate => core.methodAvailable(candidate, language));
        return available !== undefined ? available : methods[0];
    }

    function methodOptions() {
        return [core.waveformMethod, core.referenceMethod].map(method => {
            const label = core.idLabel("main.method.", method);
            return { id: method, display_name: method === core.referenceMethod
                        ? core.translator.tr("main.param.beta", label) : label,
                     available: core.languageOptions(method).some(option => option.available) };
        });
    }

    function languageOptions(method) {
        return core.languages().filter(entry => entry.methods.indexOf(method) >= 0).map(entry => ({
            id: entry.id, display_name: core.idLabel("main.language.", entry.id),
            available: core.methodAvailable(method, entry.id)
        }));
    }

    function phonemizerOptions(language, method) {
        const ids = ["auto"];
        for (const entry of core.languageOptions(method)) {
            for (const id of core.languagePhonemizers(entry.id)) {
                if (ids.indexOf(id) < 0)
                    ids.push(id);
            }
        }
        const supported = core.languagePhonemizers(language);
        return ids.map(id => ({ id: id, display_name: core.idLabel("main.phonemizer.", id),
                               available: id === "auto" || supported.indexOf(id) >= 0 }));
    }

    function modelOptions(language) {
        const target = QmlCore.normalizeLanguage(language);
        return [{ id: "none", display_name: core.translator.tr("main.modelNone"), available: true }]
                .concat(Array.from(core.backend.models || []).map(model => ({
                    id: model.id, display_name: model && model.display_name,
                    available: !!model && QmlCore.normalizeLanguage(model.language) === target
                })));
    }

    function resolvedPhonemizer(language, phonemizer, voicebankId) {
        if (phonemizer && phonemizer !== "auto")
            return phonemizer;
        const target = QmlCore.normalizeLanguage(language);
        const voice = core.voicebankById(voicebankId || "");
        if (voice && voice.suggested_language
                && QmlCore.normalizeLanguage(voice.suggested_language) === target
                && voice.suggested_phonemizer)
            return String(voice.suggested_phonemizer);
        return core.defaultPhonemizer(target);
    }

    function voicebankTypeOptions(id, selectedColor) {
        const voice = core.voicebankById(id);
        const raw = voice && voice.types ? voice.types : [];
        const options = [];
        for (let index = 0; index < raw.length; ++index) {
            const source = raw[index] || {};
            const color = String(source.color || "");
            const optionId = String(source.id || ("subbank-" + index));
            options.push({
                id: optionId,
                color: color,
                display_name: color.length ? color : core.translator.tr("main.color.default")
            });
        }
        if (!options.length) {
            options.push({
                id: "__default__",
                color: "",
                display_name: core.translator.tr("main.color.default")
            });
        }
        if (selectedColor !== undefined && selectedColor !== null) {
            const selected = String(selectedColor || "");
            let found = false;
            for (let index = 0; index < options.length; ++index) {
                if (options[index].color === selected) {
                    found = true;
                    break;
                }
            }
            if (selected.length && !found) {
                options.push({
                    id: "__custom__:" + selected,
                    color: selected,
                    display_name: selected
                });
            }
        }
        return options;
    }

    function voicebankTypeOptionAt(id, index, selectedColor) {
        const options = core.voicebankTypeOptions(id, selectedColor);
        return index >= 0 && index < options.length ? options[index] : null;
    }

    function voicebankHasColor(id, color) {
        const target = String(color || "");
        const voice = core.voicebankById(id);
        const raw = voice && voice.types ? voice.types : [];
        if (!raw.length)
            return target === "";
        for (let index = 0; index < raw.length; ++index) {
            if (String((raw[index] || {}).color || "") === target)
                return true;
        }
        return false;
    }

    function typeIdForColor(id, color) {
        const target = String(color || "");
        const options = core.voicebankTypeOptions(id, target);
        for (let index = 0; index < options.length; ++index) {
            if (options[index].color === target)
                return options[index].id;
        }
        return options.length ? options[0].id : "";
    }

    function normalizedMoraPositions(positions) {
        return MoraPositions.normalizedMoraPositions(positions);
    }

    function moraStartsFromCenters(centers, durations) {
        return MoraPositions.moraStartsFromCenters(centers, durations);
    }
}
