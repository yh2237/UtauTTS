// Goとの受け渡しは [{position: 2, role: "mora", pitch_factor: 1.2}, ...]。
// 原音はモーラの番号と役割（mora・transition・ending）で指す。表示中の原音の並びが仮のモーラだけでも、合成後の並びでも同じ原音を指す。
// unit_indexだけの項目は旧形式で、合成計画の原音の番号。
const KEY_FIELDS = ["unit_index", "position", "role", "ordinal"];
const MORA_FIELDS = ["energy_factor", "resampler_volume", "pan", "flag_entries"];

function isKeyField(key) {
    return KEY_FIELDS.indexOf(String(key)) >= 0;
}

function keyOf(units, index) {
    const list = units || [];
    const unit = list[index];
    if (!unit || unit.silent)
        return null;
    const position = Number(unit.position);
    if (!Number.isInteger(position) || position < 0)
        return null;
    const role = String(unit.role || "mora");
    let ordinal = 0;
    for (let i = 0; i < index; ++i) {
        const other = list[i];
        if (other && Number(other.position) === position && String(other.role || "mora") === role)
            ++ordinal;
    }
    const key = {position: position, role: role};
    if (ordinal > 0)
        key.ordinal = ordinal;
    return key;
}

// keysOfは、全部の原音の keyOf を一度に返す。原音ごとに keyOf を呼ぶと、ordinal を数え直すので原音の数の2乗かかる。
function keysOf(units) {
    const list = units || [];
    const keys = new Array(list.length).fill(null);
    const counts = new Map();
    for (let index = 0; index < list.length; ++index) {
        const unit = list[index];
        if (!unit)
            continue;
        const position = Number(unit.position);
        const role = String(unit.role || "mora");
        const group = position + "/" + role;
        const ordinal = counts.get(group) || 0;
        counts.set(group, ordinal + 1);
        if (unit.silent || !Number.isInteger(position) || position < 0)
            continue;
        const key = {position: position, role: role};
        if (ordinal > 0)
            key.ordinal = ordinal;
        keys[index] = key;
    }
    return keys;
}

function legacyIndexOf(units, index) {
    const unit = (units || [])[index];
    return unit && unit.unit_index !== undefined ? Number(unit.unit_index) : Number(index);
}

// keys は keysOf の結果。省くと、その場で数える。
function matches(value, units, index, keys) {
    if (!value || typeof value !== "object")
        return false;
    if (value.position === undefined)
        return value.unit_index !== undefined && Number(value.unit_index) === legacyIndexOf(units, index);
    const key = keys ? keys[index] || null : keyOf(units, index);
    return !!key && Number(value.position) === key.position
            && String(value.role || "mora") === key.role
            && Number(value.ordinal || 0) === Number(key.ordinal || 0);
}

function normalize(values) {
    const result = [];
    const list = values && typeof values.length === "number" ? Array.from(values) : [];
    for (let index = 0; index < list.length; ++index) {
        const value = list[index];
        if (!value || typeof value !== "object")
            continue;
        const copy = {};
        if (value.position !== undefined) {
            const position = Number(value.position);
            if (!Number.isInteger(position) || position < 0)
                continue;
            copy.position = position;
            copy.role = String(value.role || "mora");
            const ordinal = Number(value.ordinal || 0);
            if (Number.isInteger(ordinal) && ordinal > 0)
                copy.ordinal = ordinal;
        } else {
            // 最も古い形式は配列の位置が原音の番号。
            const unitIndex = value.unit_index === undefined ? index : Number(value.unit_index);
            if (!Number.isInteger(unitIndex) || unitIndex < 0)
                continue;
            copy.unit_index = unitIndex;
        }
        let fields = 0;
        for (const key of Object.keys(value)) {
            if (isKeyField(key) || value[key] === null || value[key] === undefined)
                continue;
            if (key === "flag_entries" && !(value[key] && value[key].length))
                continue;
            copy[key] = key === "flag_entries" ? Array.from(value[key]) : value[key];
            ++fields;
        }
        if (fields > 0)
            result.push(copy);
    }
    return result;
}

function find(values, units, index) {
    const list = values && typeof values.length === "number" ? Array.from(values) : [];
    for (const value of list) {
        if (matches(value, units, index))
            return value;
    }
    return null;
}

// findByUnitは、原音ごとの find の結果を並べて返す。
function findByUnit(values, units) {
    const list = values && typeof values.length === "number" ? Array.from(values) : [];
    const unitList = units || [];
    const result = new Array(unitList.length).fill(null);
    if (!list.length)
        return result;
    // find と同じく、同じ原音に当たる項目が複数あれば前のものを使う。
    const keyed = new Map();
    const legacy = new Map();
    for (let order = 0; order < list.length; ++order) {
        const value = list[order];
        if (!value || typeof value !== "object")
            continue;
        if (value.position === undefined) {
            const unitIndex = value.unit_index === undefined ? NaN : Number(value.unit_index);
            if (!Number.isNaN(unitIndex) && !legacy.has(unitIndex))
                legacy.set(unitIndex, order);
            continue;
        }
        const name = Number(value.position) + "/" + String(value.role || "mora") + "/" + Number(value.ordinal || 0);
        if (!keyed.has(name))
            keyed.set(name, order);
    }
    const keys = keysOf(unitList);
    for (let index = 0; index < unitList.length; ++index) {
        const legacyIndex = legacyIndexOf(unitList, index);
        let best = !Number.isNaN(legacyIndex) && legacy.has(legacyIndex) ? legacy.get(legacyIndex) : -1;
        const key = keys[index];
        if (key) {
            const order = keyed.get(key.position + "/" + key.role + "/" + (key.ordinal || 0));
            if (order !== undefined && (best < 0 || order < best))
                best = order;
        }
        if (best >= 0)
            result[index] = list[best];
    }
    return result;
}

function validValue(key, value) {
    return String(key || "").length && !isKeyField(key) && value !== undefined && value !== null
            && !(typeof value === "number" && !Number.isFinite(value));
}

// 旧形式の項目は、編集した時点でモーラと役割の鍵へ書き換える。
function entryFor(result, units, index, keys) {
    const key = keys[index] || null;
    if (!key)
        return null;
    const existing = result.findIndex(item => matches(item, units, index, keys));
    if (existing >= 0) {
        const entry = result[existing];
        if (entry.position === undefined) {
            const converted = Object.assign({}, key);
            for (const field of Object.keys(entry)) {
                if (!isKeyField(field))
                    converted[field] = entry[field];
            }
            result[existing] = converted;
            return converted;
        }
        return entry;
    }
    const entry = Object.assign({}, key);
    result.push(entry);
    return entry;
}

function targetOf(item, units) {
    if (item.position !== undefined)
        return item;
    return keyOf(units, (units || []).findIndex((unit, index) => legacyIndexOf(units, index) === item.unit_index));
}

function clearMoraField(items, units, moraKey, field) {
    if (!moraKey || moraKey.role !== "mora" || MORA_FIELDS.indexOf(String(field)) < 0)
        return;
    for (const item of items) {
        const target = targetOf(item, units);
        if (target && target.position === moraKey.position && target.role !== "mora")
            delete item[String(field)];
    }
}

function update(values, units, index, key, value) {
    return updateMany(values, units, [index], key, value);
}

function updateMany(values, units, indices, key, value) {
    const result = normalize(values);
    if (!validValue(key, value))
        return result;
    const keys = keysOf(units);
    for (const index of indices || []) {
        const entry = entryFor(result, units, Number(index), keys);
        if (!entry)
            continue;
        entry[String(key)] = value;
        clearMoraField(result, units, keys[Number(index)], key);
    }
    return normalize(result);
}

function removeField(values, units, index, key) {
    const result = normalize(values);
    for (const item of result) {
        if (matches(item, units, index))
            delete item[String(key)];
    }
    clearMoraField(result, units, keyOf(units, index), key);
    return normalize(result);
}

function removeKey(values, key) {
    return normalize(normalize(values).map(item => {
        const copy = Object.assign({}, item);
        delete copy[String(key)];
        return copy;
    }));
}

function remove(values, units, index) {
    const key = keyOf(units, index);
    return normalize(values).filter(item => {
        const target = targetOf(item, units);
        return !matches(item, units, index)
                && !(key && key.role === "mora" && target && target.position === key.position);
    });
}

function withoutLegacy(values) {
    return normalize(values).filter(item => item.position !== undefined);
}

// forRequestは、保存用のflag_entriesを合成要求のflags文字列にする。
function forRequest(values, formatEntries) {
    return normalize(values).map(item => {
        if (!item.flag_entries)
            return item;
        const copy = Object.assign({}, item);
        delete copy.flag_entries;
        const flags = formatEntries(item.flag_entries);
        if (flags.length)
            copy.flags = flags;
        return copy;
    }).filter(item => Object.keys(item).some(key => !isKeyField(key)));
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {keyOf, matches, normalize, find, findByUnit, update, updateMany, removeField, removeKey, remove, withoutLegacy, forRequest};
