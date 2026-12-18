.pragma library

function clamp(value, minimum, maximum) {
    return Math.max(minimum, Math.min(maximum, value));
}

function scrollMaximum(contentWidth, viewportWidth) {
    return Math.max(0, contentWidth - viewportWidth);
}

function visibleRatio(contentWidth, viewportWidth) {
    return contentWidth > 0 ? Math.min(1, viewportWidth / contentWidth) : 1;
}

function scrollPosition(contentX, maximum) {
    return maximum > 0 ? contentX / maximum : 0;
}

function snap(value, step, enabled) {
    if (!enabled || !(step > 0))
        return value;
    return Math.round(value / step) * step;
}

function positionToX(position, sidePadding, pixelsPerUnit) {
    return sidePadding + Number(position) * pixelsPerUnit;
}

function xToPosition(x, sidePadding, pixelsPerUnit) {
    return (Number(x) - sidePadding) / pixelsPerUnit;
}

function fingerSpan(fingers) {
    const points = Object.values(fingers);
    if (points.length < 2)
        return null;
    return {x: points[1].x - points[0].x, y: points[1].y - points[0].y};
}

function fingersUpright(fingers) {
    const span = fingerSpan(fingers);
    return span !== null && Math.abs(span.y) > Math.abs(span.x);
}

function showHud(editor, x, y, text) {
    editor.hudText = text;
    editor.hudX = x;
    editor.hudY = y;
}

function hideHud(editor) {
    editor.hudText = "";
}
