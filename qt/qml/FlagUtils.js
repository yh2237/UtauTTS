.pragma library

// FlagUtilsは構造化されたFlagEntry配列 [{key, value, raw_value, has_value}] を扱う。
// フラグは発話もユニットもこの配列で持ち、文字列は合成要求と表示の欄を作るときだけ組み立てる。
// 文字列の区切り方はレンダラーとリサンプラーで変わるので、解析はGo（Backend.parseFlags）だけが行う。

// Goのflags.Validateと同じく、英字・数字・+・-・.だけを残す。
function sanitizeFlags(raw) {
    return String(raw || "").replace(/[^A-Za-z0-9+\-.]+/g, "");
}

function normalizeEntry(item) {
    if (!item || typeof item !== "object")
        return null;
    const key = sanitizeFlags(item.key || "");
    if (!key.length)
        return null;
    const hasValue = !!item.has_value;
    if (!hasValue)
        return { key: key, value: 0, raw_value: "", has_value: false };
    const num = Math.round(Number(item.value));
    if (!Number.isFinite(num))
        return { key: key, value: 0, raw_value: "", has_value: false };
    const rawValue = item.raw_value !== undefined && String(item.raw_value).length
            ? sanitizeFlags(item.raw_value)
            : String(num);
    return { key: key, value: num, raw_value: rawValue, has_value: true };
}

// C++から来たQVariantListはArray.isArrayがfalseになるので、配列に写して扱う。
function toArray(value) {
    if (Array.isArray(value))
        return value;
    if (value && typeof value === "object" && typeof value.length === "number")
        return Array.from(value);
    return [];
}

function normalizeEntries(entries) {
    const list = toArray(entries);
    const result = [];
    const indexByKey = {};
    for (let i = 0; i < list.length; ++i) {
        const entry = normalizeEntry(list[i]);
        if (!entry)
            continue;
        if (indexByKey[entry.key] !== undefined) {
            result[indexByKey[entry.key]] = entry;
        } else {
            indexByKey[entry.key] = result.length;
            result.push(entry);
        }
    }
    return result;
}

function decodeEntries(jsonOrArray) {
    if (jsonOrArray && typeof jsonOrArray === "object")
        return normalizeEntries(jsonOrArray);
    const text = String(jsonOrArray || "").trim();
    if (!text.length || text === "[]")
        return [];
    try {
        const parsed = JSON.parse(text);
        return Array.isArray(parsed) ? normalizeEntries(parsed) : [];
    } catch (e) {
        return [];
    }
}

function encodeEntries(entries) {
    return JSON.stringify(normalizeEntries(entries));
}

function formatEntries(entries) {
    const list = normalizeEntries(entries);
    let out = "";
    for (let i = 0; i < list.length; ++i) {
        const e = list[i];
        out += e.has_value ? (e.key + (e.raw_value || String(e.value))) : e.key;
    }
    return out;
}

function parseWithBackend(backend, raw, renderer, resampler) {
    const cleaned = sanitizeFlags(raw);
    if (!cleaned.length)
        return { entries: [], canonical: "", error: "", async: false };
    if (!backend || typeof backend.parseFlags !== "function")
        return { entries: [], canonical: "", error: "parser-unavailable", async: false };
    const res = backend.parseFlags(cleaned, String(renderer || ""), String(resampler || ""));
    if (!res)
        return { entries: [], canonical: "", error: "parser-unavailable", async: false };
    if (res._async)
        return { entries: [], canonical: cleaned, error: "", async: true };
    if (res._error)
        return { entries: [], canonical: "", error: String(res._error), async: false };
    const entries = normalizeEntries(res.entries || []);
    return {
        entries: entries,
        canonical: formatEntries(entries),
        error: "",
        async: false
    };
}

function descriptorKeys(descriptor) {
    if (!descriptor)
        return [];
    const keys = [];
    const primary = String(descriptor.flag || "");
    if (primary.length)
        keys.push(primary);
    const aliases = descriptor.aliases || [];
    for (let i = 0; i < aliases.length; ++i) {
        const alias = String(aliases[i] || "");
        if (alias.length && keys.indexOf(alias) < 0)
            keys.push(alias);
    }
    if (String(descriptor.type || "") === "options") {
        const opts = descriptor.options || [];
        for (let i = 0; i < opts.length; ++i) {
            const key = optionKey(opts[i]);
            if (key.length && keys.indexOf(key) < 0)
                keys.push(key);
        }
    }
    return keys;
}

// GoのOptionKeyと同じく、選択肢の文字列からフラグ名を取り出す（"E"→"E"、"X1"→"X"）。
function optionKey(option) {
    return String(option || "").trim().replace(/[+-]?\d+$/, "");
}

function canonicalKeyFor(key, descriptors) {
    const target = String(key || "");
    const list = descriptors || [];
    for (let i = 0; i < list.length; ++i) {
        if (descriptorKeys(list[i]).indexOf(target) >= 0)
            return String(list[i].flag || target);
    }
    return target;
}

function descriptorByKey(key, descriptors) {
    const target = String(key || "");
    const list = descriptors || [];
    for (let i = 0; i < list.length; ++i) {
        if (descriptorKeys(list[i]).indexOf(target) >= 0)
            return list[i];
    }
    return null;
}

function findEntry(entries, descriptor) {
    const keys = descriptorKeys(descriptor);
    const list = normalizeEntries(entries);
    for (let i = list.length - 1; i >= 0; --i) {
        if (keys.indexOf(list[i].key) >= 0)
            return list[i];
    }
    return null;
}

function mergeLayers(descriptors, layers) {
    const list = toArray(layers);
    const result = [];
    const indexByCanonical = {};
    for (let li = 0; li < list.length; ++li) {
        const entries = normalizeEntries(list[li]);
        for (let ei = 0; ei < entries.length; ++ei) {
            const entry = entries[ei];
            const canon = canonicalKeyFor(entry.key, descriptors);
            if (indexByCanonical[canon] !== undefined) {
                result[indexByCanonical[canon]] = entry;
            } else {
                indexByCanonical[canon] = result.length;
                result.push(entry);
            }
        }
    }
    return result;
}

function descriptorDefault(descriptor) {
    if (!descriptor)
        return 0;
    const type = String(descriptor.type || "numerical");
    if (type === "toggle")
        return false;
    if (type === "options") {
        const opts = descriptor.options || [];
        const emptyIdx = opts.indexOf("");
        return emptyIdx >= 0 ? emptyIdx : 0;
    }
    return descriptor.default !== undefined ? Number(descriptor.default) : 0;
}

function valueFromEntry(entry, descriptor) {
    const type = String((descriptor && descriptor.type) || "numerical");
    if (!entry)
        return descriptorDefault(descriptor);
    if (type === "toggle")
        return true;
    if (type === "options") {
        const opts = (descriptor && descriptor.options) || [];
        const text = entry.has_value ? (entry.key + (entry.raw_value || String(entry.value))) : entry.key;
        const exact = opts.indexOf(text);
        if (exact >= 0)
            return exact;
        if (entry.has_value && entry.value >= 0 && entry.value < opts.length)
            return entry.value;
        return descriptorDefault(descriptor);
    }
    const minVal = descriptor && descriptor.min !== undefined ? Number(descriptor.min) : -100;
    const maxVal = descriptor && descriptor.max !== undefined ? Number(descriptor.max) : 100;
    let numeric;
    if (entry.has_value) {
        numeric = Number(entry.value);
        if (entry.key === "gw" && String(descriptor.flag || "") === "MG")
            numeric = Math.round(numeric / 5.0);
    } else if (entry.key === "W") {
        numeric = 100;
    } else {
        return descriptorDefault(descriptor);
    }
    return Math.max(minVal, Math.min(maxVal, numeric));
}

function defaultValueFor(descriptor, fallbackEntries) {
    const fallbackMatch = fallbackEntries ? findEntry(fallbackEntries, descriptor) : null;
    return fallbackMatch ? valueFromEntry(fallbackMatch, descriptor) : descriptorDefault(descriptor);
}

function valueFor(entries, descriptor, fallbackEntries) {
    const match = findEntry(entries, descriptor);
    if (match)
        return valueFromEntry(match, descriptor);
    return defaultValueFor(descriptor, fallbackEntries);
}

function isModified(entries, descriptor, fallbackEntries) {
    const match = findEntry(entries, descriptor);
    if (!match)
        return false;
    return valueFromEntry(match, descriptor) !== defaultValueFor(descriptor, fallbackEntries);
}

function removeFlag(entries, descriptor) {
    const keys = descriptorKeys(descriptor);
    return normalizeEntries(entries).filter(e => keys.indexOf(e.key) < 0);
}

function setNumerical(entries, descriptor, numericValue, fallbackEntries) {
    const minVal = descriptor && descriptor.min !== undefined ? Number(descriptor.min) : -100;
    const maxVal = descriptor && descriptor.max !== undefined ? Number(descriptor.max) : 100;
    const rounded = Math.max(minVal, Math.min(maxVal, Math.round(Number(numericValue))));
    const defVal = Math.round(Number(defaultValueFor(descriptor, fallbackEntries)));
    const cleaned = removeFlag(entries, descriptor);
    if (rounded === defVal)
        return cleaned;
    cleaned.push({
        key: String(descriptor.flag || ""),
        value: rounded,
        raw_value: String(rounded),
        has_value: true
    });
    return cleaned;
}

function setToggle(entries, descriptor, enabled, fallbackEntries) {
    const defVal = !!defaultValueFor(descriptor, fallbackEntries);
    const cleaned = removeFlag(entries, descriptor);
    if (!!enabled === defVal)
        return cleaned;
    if (enabled) {
        cleaned.push({
            key: String(descriptor.flag || ""),
            value: 0,
            raw_value: "",
            has_value: false
        });
    }
    return cleaned;
}

function setOption(entries, descriptor, index, fallbackEntries) {
    const opts = (descriptor && descriptor.options) || [];
    const defVal = defaultValueFor(descriptor, fallbackEntries);
    const cleaned = removeFlag(entries, descriptor);
    if (index === defVal)
        return cleaned;
    if (index >= 0 && index < opts.length) {
        const chosen = String(opts[index] || "").trim();
        const key = optionKey(chosen) || String(descriptor.flag || "");
        const rawValue = chosen.slice(optionKey(chosen).length);
        if (chosen.length && key.length) {
            cleaned.push(rawValue.length
                    ? { key: key, value: parseInt(rawValue, 10), raw_value: rawValue, has_value: true }
                    : { key: key, value: 0, raw_value: "", has_value: false });
        }
    }
    return cleaned;
}

function canonicalKeys(entries, descriptors) {
    const result = {};
    for (const entry of normalizeEntries(entries))
        result[canonicalKeyFor(entry.key, descriptors)] = formatEntries([entry]);
    return result;
}

// applyChangesは、beforeからafterで変わったフラグだけをentriesへ写す。複数のユニットを一度に編集するときに使う。
function applyChanges(entries, before, after, descriptors) {
    const old = canonicalKeys(before, descriptors);
    const next = canonicalKeys(after, descriptors);
    const changed = {};
    for (const key of Object.keys(old).concat(Object.keys(next))) {
        if (old[key] !== next[key])
            changed[key] = true;
    }
    const result = normalizeEntries(entries).filter(e => !changed[canonicalKeyFor(e.key, descriptors)]);
    for (const entry of normalizeEntries(after)) {
        if (changed[canonicalKeyFor(entry.key, descriptors)])
            result.push(entry);
    }
    return result;
}

function withoutPhraseFlags(entries, descriptors) {
    return normalizeEntries(entries).filter(entry => {
        const descriptor = descriptorByKey(entry.key, descriptors);
        return !descriptor || String(descriptor.scope || "frame") !== "phrase";
    });
}

function filterDescriptorsByScope(descriptors, allowedScope) {
    const list = descriptors || [];
    const scope = String(allowedScope || "");
    if (!scope.length)
        return list.slice();
    return list.filter(d => String((d && d.scope) || "frame") === scope);
}
