.pragma library
.import "EditorCanvas.js" as EditorCanvas

function paint(ctx, root, viewport, canvasX, qt, theme, width, height) {
    EditorCanvas.begin(ctx, width, height);
    ctx.translate(-canvasX, 0);
    const center = height / 2;
    const scale = root.pitchScale(height);
    const viewLeft = viewport.contentX - 40;
    const viewRight = viewport.contentX + viewport.width + 40;
    const inView = x => x >= viewLeft && x <= viewRight;
    ctx.strokeStyle = root.axisColor;
    ctx.beginPath();
    ctx.moveTo(Math.max(0, viewLeft), center);
    ctx.lineTo(Math.min(root.graphWidth, viewRight), center);
    ctx.stroke();
    ctx.strokeStyle = root.axisColor;
    ctx.globalAlpha = 0.45;
    ctx.lineWidth = 1;
    for (let index = 1; index < root.morae.length; ++index) {
        if (!root.durationIsEditable(index))
            continue;
        const hot = index === root.hoveredStrip;
        ctx.strokeStyle = hot ? root.accentColor : root.axisColor;
        ctx.globalAlpha = hot ? 0.9 : 0.45;
        ctx.lineWidth = hot ? 2 : 1;
        const x = root.pointX(index);
        if (!inView(x))
            continue;
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, height);
        ctx.stroke();
    }
    if (root.durationIsEditable(root.morae.length - 1)) {
        const endX = root.sidePadding + root.endTime() * root.durationScale;
        if (inView(endX)) {
            ctx.strokeStyle = root.hoveredEnd ? root.accentColor : root.axisColor;
            ctx.lineWidth = root.hoveredEnd ? 2 : 1;
            ctx.beginPath();
            ctx.moveTo(endX, 0);
            ctx.lineTo(endX, height);
            ctx.stroke();
            ctx.lineWidth = 1;
        }
    }
    ctx.globalAlpha = 1;
    if (!root.points.length)
        return;
    ctx.strokeStyle = root.accentColor;
    ctx.fillStyle = root.accentColor;
    ctx.lineWidth = 2;
    ctx.beginPath();
    let started = false;
    for (let index = 0; index < root.points.length; ++index) {
        if (!root.pointIsEditable(index)) {
            started = false;
            continue;
        }
        const x = root.pointX(index);
        if (!inView(x)) {
            started = false;
            continue;
        }
        const y = center - root.pitchAt(index) * scale;
        if (started)
            ctx.lineTo(x, y);
        else {
            ctx.moveTo(x, y);
            started = true;
        }
    }
    ctx.stroke();
    for (let index = 0; index < root.points.length; ++index) {
        if (!root.pointIsEditable(index))
            continue;
        const px = root.pointX(index);
        if (!inView(px))
            continue;
        const py = center - root.pitchAt(index) * scale;
        const hot = index === root.hoveredPoint;
        ctx.beginPath();
        ctx.arc(px, py, hot ? 9 : 6, 0, Math.PI * 2);
        ctx.fill();
        if (hot) {
            ctx.globalAlpha = 0.25;
            ctx.beginPath();
            ctx.arc(px, py, 13, 0, Math.PI * 2);
            ctx.fill();
            ctx.globalAlpha = 1;
        }
        if (root.isPointSelected(index)) {
            ctx.strokeStyle = root.labelColor;
            ctx.lineWidth = 2;
            ctx.beginPath();
            ctx.arc(px, py, 10, 0, Math.PI * 2);
            ctx.stroke();
            ctx.lineWidth = 1;
        }
    }
    if (root.selectionBand) {
        const band = root.selectionBand;
        const left = Math.min(band.x0, band.x1);
        const top = Math.min(band.y0, band.y1);
        ctx.fillStyle = qt.rgba(root.accentColor.r, root.accentColor.g,
                                root.accentColor.b, 0.12);
        ctx.fillRect(left, top, Math.abs(band.x1 - band.x0),
                     Math.abs(band.y1 - band.y0));
        ctx.strokeStyle = root.accentColor;
        ctx.lineWidth = 1;
        ctx.strokeRect(left, top, Math.abs(band.x1 - band.x0),
                       Math.abs(band.y1 - band.y0));
    }
}
