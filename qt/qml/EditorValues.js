// 原音エディタの表示値計算。QMLとテストで共有する。
function unitAt(units, index) {
    if (index < 0 || index >= units.length)
        return null;
    return units[index];
}

function unitValue(units, override, previewUnit, index, key) {
    if (previewUnit && Number(previewUnit.index) === Number(index)
            && String(previewUnit.key) === String(key))
        return previewUnit.value;
    if (override && override[key] !== undefined)
        return override[key];
    const unit = unitAt(units, index);
    const overrideFlag = String(key) + "_override";
    if (String(key).indexOf("resampler_") === 0 && unit
            && unit[overrideFlag] !== true)
        return paramRange(key).def;
    return unit && unit[key] !== undefined ? unit[key] : paramRange(key).def;
}

function moraUnitIndices(units) {
    const result = [];
    for (let index = 0; index < units.length; ++index) {
        if (units[index] && !units[index].silent && String(units[index].role || "mora") === "mora")
            result.push(index);
    }
    return result;
}

function commonUnitValue(units, overrides, key, findByUnit) {
    const counts = new Map();
    const matched = findByUnit(overrides, units);
    let best = paramRange(key).def, bestCount = 0;
    for (const index of moraUnitIndices(units)) {
        const value = Number(unitValue(units, matched[index], null, index, key));
        const count = (counts.get(value) || 0) + 1;
        counts.set(value, count);
        if (count > bestCount) {
            best = value;
            bestCount = count;
        }
    }
    return best;
}

function paramRange(key) {
    switch (String(key)) {
    case "pitch_factor":
    case "energy_factor":
        return {min: 0.1, max: 4.0, def: 1.0, isFloat: true};
    case "resampler_volume":
        return {min: 0, max: 200, def: 100, isFloat: false};
    case "pan":
        return {min: -100, max: 100, def: 0, isFloat: false};
    case "consonant_ms":
    case "preutterance_ms":
    case "overlap_ms":
        return {min: 0, max: 1000, def: 0, isFloat: false};
    case "offset_ms":
    case "cutoff_ms":
        return {min: -2000, max: 5000, def: 0, isFloat: false};
    default:
        return {min: 0, max: 100, def: 0, isFloat: false};
    }
}

function formatPan(value) {
    const pan = Math.round(Number(value)) || 0;
    return pan === 0 ? "C" : (pan < 0 ? "L" : "R") + Math.abs(pan);
}

function parsePan(text, fallback) {
    const value = String(text || "").trim().toUpperCase();
    if (value === "C")
        return 0;
    const side = value.charAt(0) === "L" ? -1 : value.charAt(0) === "R" ? 1 : 0;
    const digits = side ? value.slice(1).trim() : value;
    const number = Number(digits);
    if (!digits.length || !Number.isFinite(number))
        return fallback;
    const pan = side ? side * Math.abs(number) : number;
    return Math.max(-100, Math.min(100, Math.round(pan)));
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {unitAt, unitValue, moraUnitIndices, commonUnitValue, paramRange, formatPan, parsePan};
