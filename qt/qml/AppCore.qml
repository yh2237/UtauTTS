pragma ComponentBehavior: Bound

import QtQuick
import UtauTTS.Platform 1.0
import "MoraPositions.js" as MoraPositions

QtObject {
    id: core
    required property var backend
    required property var translator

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
        if (core.modelById(migrated))
            return migrated;
        return core.defaultModelIdForLanguage(language);
    }

    function defaultModelId() {
        const configured = String(core.backend.defaultModelId || "none");
        return configured === "none" || core.modelById(configured)
                ? configured : (core.backend.models.length ? core.backend.models[0].id : "none");
    }

    function modelsForLanguage(language) {
        const normalized = String(language || "ja").toLowerCase();
        const result = [];
        const list = core.backend.models || [];
        for (let index = 0; index < list.length; ++index) {
            const model = list[index];
            const modelLanguage = String((model && model.language) || "").trim().toLowerCase();
            if (normalized === "ja" ? (!modelLanguage.length || modelLanguage === "ja")
                                    : modelLanguage === normalized)
                result.push(model);
        }
        return result;
    }

    function defaultModelIdForLanguage(language) {
        const normalized = String(language || "ja").toLowerCase();
        if (normalized === "en" || normalized === "zh") {
            if (String(core.backend.defaultModelId || "none") === "none")
                return "none";
            for (let index = 0; index < core.backend.models.length; ++index) {
                const model = core.backend.models[index];
                if (String(model.language || "").toLowerCase() === normalized)
                    return model.id;
            }
            return "none";
        }
        if (normalized !== "ja")
            return "none";
        const selected = core.defaultModelId();
        if (selected === "none")
            return "none";
        const configured = core.modelById(selected);
        if (!configured || !String(configured.language || "").trim()
                || String(configured.language).toLowerCase() === "ja")
            return configured ? configured.id : "none";
        for (let index = 0; index < core.backend.models.length; ++index) {
            const model = core.backend.models[index];
            if (!String(model.language || "").trim()
                    || String(model.language).toLowerCase() === "ja")
                return model.id;
        }
        return "none";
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

    function defaultPhonemizer(language) {
        if (language === "en")
            return "en-arpasing";
        if (language === "zh")
            return "zh-cvvc";
        if (language === "es")
            return "es-syllable";
        if (language === "pt")
            return "pt-syllable";
        return "ja-kana";
    }

    readonly property var waveformLanguages: ["ja", "en"]

    function supportsWaveform(language) {
        return core.waveformLanguages.indexOf(String(language || "ja").toLowerCase()) >= 0;
    }

    function referenceLanguages() {
        const result = [];
        for (const provider of Array.from(core.backend.referenceProviders || [])) {
            const language = String((provider || {}).language || "");
            if (language.length && language !== "ja" && result.indexOf(language) < 0)
                result.push(language);
        }
        return result;
    }

    function defaultMethod(language, voicebankId) {
        const id = String(language || "ja").toLowerCase();
        const voice = core.voicebankById(voicebankId || "");
        const recorded = String((voice || {}).suggested_language || id);
        if (!core.supportsWaveform(id) || (recorded !== id && core.referenceLanguages().indexOf(id) >= 0))
            return "reference-matching";
        return "waveform-synthesis";
    }

    // 保存済みのプロジェクトには古い識別子が入っているため、今の名前へ直す。
    function normalizeMethod(method, language) {
        const value = String(method || "");
        const id = String(language || "ja").toLowerCase();
        if ((value === "reference" || value === "reference-matching") && id !== "ja")
            return "reference-matching";
        return core.supportsWaveform(language) ? "waveform-synthesis" : "reference-matching";
    }

    function methodOptions(language, selectedMethod) {
        const options = [];
        if (core.supportsWaveform(language))
            options.push({ id: "waveform-synthesis", display_name: core.translator.tr("main.method.native") });
        const available = core.referenceLanguages().indexOf(String(language || "ja").toLowerCase()) >= 0;
        if (available || core.normalizeMethod(selectedMethod, language) === "reference-matching") {
            const name = core.translator.tr("main.param.beta", core.translator.tr("main.method.reference"));
            options.push({ id: "reference-matching", display_name: available ? name : core.missingLabel(name) });
        }
        return options;
    }

    function languageOptions(selectedLanguage) {
        const labels = {
            "ja": core.translator.tr("main.language.ja"),
            "en": core.translator.tr("main.language.en"),
            "zh": core.translator.tr("main.language.zh"),
            "es": core.translator.tr("main.language.es"),
            "pt": core.translator.tr("main.language.pt")
        };
        const options = core.waveformLanguages.map(id => ({ id: id, display_name: labels[id] }));
        const beta = id => core.translator.tr("main.param.beta", labels[id] || id);
        for (const id of core.referenceLanguages()) {
            if (!core.supportsWaveform(id))
                options.push({ id: id, display_name: beta(id) });
        }
        const selected = String(selectedLanguage || "");
        if (selected.length && !options.some(option => option.id === selected))
            options.push({ id: selected, display_name: core.missingLabel(beta(selected)) });
        return options;
    }

    function phonemizerOptions(language) {
        const labels = {
            "auto": core.translator.tr("main.phonemizer.auto"),
            "ja-kana": core.translator.tr("main.phonemizer.jaKana"),
            "en-arpasing": core.translator.tr("main.phonemizer.enArpasing"),
            "en-delta": core.translator.tr("main.phonemizer.enDelta"),
            "en-vccv": core.translator.tr("main.phonemizer.enVccv"),
            "en-cv": core.translator.tr("main.phonemizer.enCv"),
            "zh-cvvc": core.translator.tr("main.phonemizer.zhCvvc"),
            "es-syllable": core.translator.tr("main.phonemizer.esSyllable"),
            "pt-syllable": core.translator.tr("main.phonemizer.ptSyllable")
        };
        if (language === "en")
            return ["auto", "en-arpasing", "en-delta", "en-vccv", "en-cv"].map(
                        id => ({id: id, display_name: labels[id]}));
        const id = core.defaultPhonemizer(language);
        return ["auto", id].map(value => ({id: value, display_name: labels[value]}));
    }

    function resolvedPhonemizer(language, phonemizer, voicebankId) {
        language = language || "ja";
        phonemizer = phonemizer || "auto";
        if (phonemizer !== "auto")
            return phonemizer;
        const voice = core.voicebankById(voicebankId || "");
        if (voice && String(voice.suggested_language || "") === language
                && voice.suggested_phonemizer)
            return String(voice.suggested_phonemizer);
        return core.defaultPhonemizer(language);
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
