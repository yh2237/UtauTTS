.pragma library

// 更新の確認とダウンロード。hostはApplicationWindow、dialogsはMainDialogs。
function versionParts(version) {
    const match = /(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:-beta\.(\d+))?/.exec(String(version));
    if (!match)
        return null;
    const parts = [];
    for (let index = 1; index <= 3; ++index)
        parts.push(match[index] ? parseInt(match[index], 10) : 0);
    // 4番目は正式版1・ベータ版0、5番目はベータ番号。同じ版ではベータ版を正式版より前に並べる。
    parts.push(match[4] ? 0 : 1);
    parts.push(match[4] ? parseInt(match[4], 10) : 0);
    return parts;
}

function compareVersions(a, b) {
    const partsA = versionParts(a);
    const partsB = versionParts(b);
    if (!partsA || !partsB)
        return 0;
    const length = Math.max(partsA.length, partsB.length);
    for (let index = 0; index < length; ++index) {
        const valueA = partsA[index] || 0;
        const valueB = partsB[index] || 0;
        if (valueA !== valueB)
            return valueA < valueB ? -1 : 1;
    }
    return 0;
}

function releaseAssetURL(release, qt) {
    const packageName = qt.platform.os === "linux"
            ? "UtauTTS-linux-x64.zip"
            : qt.platform.os === "osx"
            ? "UtauTTS-mac-arm64.zip"
            : "UtauTTS-win-x64.zip";
    const assets = release && Array.isArray(release.assets) ? release.assets : [];
    for (const asset of assets) {
        if (asset && asset.name === packageName && asset.browser_download_url)
            return String(asset.browser_download_url);
    }
    return "";
}

function isNewerRelease(left, right) {
    const versionOrder = compareVersions(left.tag_name, right.tag_name);
    if (versionOrder !== 0)
        return versionOrder > 0;
    if (!!left.prerelease !== !!right.prerelease)
        return !left.prerelease;
    const leftDate = Date.parse(String(left.published_at || left.created_at || ""));
    const rightDate = Date.parse(String(right.published_at || right.created_at || ""));
    return Number.isFinite(leftDate) && leftDate > rightDate;
}

function selectUpdateRelease(data, allowPreRelease, qt) {
    const releases = Array.isArray(data) ? data : [data];
    let selected = null;
    for (const release of releases) {
        if (!release || release.draft || (!allowPreRelease && release.prerelease))
            continue;
        if (!release.tag_name || compareVersions(release.tag_name, qt.application.version) <= 0)
            continue;
        if (!releaseAssetURL(release, qt))
            continue;
        if (!selected || isNewerRelease(release, selected))
            selected = release;
    }
    return selected;
}

function check(host, dialogs, qt) {
    const request = new XMLHttpRequest();
    request.timeout = 10000;
    const allowPreRelease = host.appBackend.preReleaseUpdateCheckEnabled;
    const endpoint = allowPreRelease
            ? "https://api.github.com/repos/yh2237/UtauTTS/releases?per_page=100"
            : "https://api.github.com/repos/yh2237/UtauTTS/releases/latest";
    request.open("GET", endpoint);
    request.onreadystatechange = function() {
        if (request.readyState !== XMLHttpRequest.DONE)
            return;
        if (request.status !== 200)
            return;
        let data;
        try {
            data = JSON.parse(request.responseText);
        } catch (error) {
            return;
        }
        const release = selectUpdateRelease(data, allowPreRelease, qt);
        if (!release)
            return;
        const latest = String(release.tag_name);
        const suppressed = host.appBackend.suppressedUpdateVersion();
        if (suppressed && compareVersions(latest, suppressed) <= 0)
            return;
        host.updateSuppressVersion = false;
        host.updateAvailableVersion = latest;
        host.updateReleaseNotes = release.body ? String(release.body) : "";
        host.updateReleaseUrl = release.html_url ? String(release.html_url) : "";
        host.updateDownloadUrl = releaseAssetURL(release, qt);
        host.updateAvailablePreRelease = !!release.prerelease;
        dialogs.updateDialog.open();
    };
    request.send();
}

function perform(host, dialogs, qt) {
    if (!host.updateDownloadUrl) {
        qt.openUrlExternally(host.updateReleaseUrl);
        return;
    }
    host.updateDownloadReceived = 0;
    host.updateDownloadTotal = 0;
    if (host.appBackend.startUpdateDownload(host.updateDownloadUrl, host.updateAvailableVersion)) {
        dialogs.updateDialog.close();
        dialogs.updateProgressDialog.open();
    } else {
        dialogs.updateDialog.close();
        qt.openUrlExternally(host.updateReleaseUrl);
    }
}
