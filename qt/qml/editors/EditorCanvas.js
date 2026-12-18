.pragma library

function begin(ctx, width, height) {
    ctx.reset();
    ctx.clearRect(0, 0, width, height);
}

function isBlackKey(toneNames, midi) {
    const pc = ((midi % 12) + 12) % 12;
    return toneNames[pc].length > 1;
}

function drawTimeGrid(ctx, root, left, width, top, height) {
    for (const time of root.timeGridTimes(left, width))
        ctx.fillRect(Math.round(root.timeToX(time)), top, 1, height);
}

function fillBoundaryLine(ctx, x, top, height) {
    ctx.fillRect(Math.round(x) - 1, top, 2, height);
}
