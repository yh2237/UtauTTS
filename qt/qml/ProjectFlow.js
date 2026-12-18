.pragma library
.import "ProjectIO.js" as ProjectIO
.import "FlagUtils.js" as FlagUtils
.import "UtteranceEdit.js" as UtteranceEdit

// プロジェクトの保存・読み込みと確認ダイアログ。
// ctxはwindow・utterances・editorContent・dialogs・qt・platform・listContainを持つ。

function projectNameWithoutSuffix(host) {
    const name = host.projectDisplayName;
    return name.toLowerCase().endsWith(".utautts") ? name.slice(0, -8) : name;
}

function openProjectSaveDialog(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    if (ctx.platform.hasNativeFileDialog) {
        const destination = host.projectFile.toString().length
                ? host.projectFile : host.appBackend.defaultSaveFile("untitled.utautts");
        ctx.dialogs.projectSaveDialog.currentFile = destination;
        ctx.dialogs.projectSaveDialog.open();
        return;
    }
    // Web版は保存先を選べないため、名前を決めてからダウンロードする。
    ctx.dialogs.projectNameDialog.projectName = projectNameWithoutSuffix(host);
    ctx.dialogs.projectNameDialog.open();
}

// Web版の保存名から保存先を作る。ファイル名に使えない文字は置き換える。
function saveProjectAsNamed(ctx, name) {
    const host = ctx.window;
    let base = String(name || "").replace(/[\\/:*?"<>|]/g, "_").trim();
    if (base.toLowerCase().endsWith(".utautts"))
        base = base.slice(0, -8).trim();
    if (!base.length)
        base = host.translator.tr("main.untitled");
    saveProjectTo(ctx, host.appBackend.defaultSaveFile(base + ".utautts"));
}

function saveCurrentProject(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    if (!host.projectFile.toString().length) {
        openProjectSaveDialog(ctx);
        return;
    }
    saveProjectTo(ctx, host.projectFile);
}

function openUstxExportDialog(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    const destination = host.appBackend.defaultSaveFile("untitled.ustx");
    if (ctx.platform.hasNativeFileDialog) {
        ctx.dialogs.ustxExportFileDialog.currentFile = destination;
        ctx.dialogs.ustxExportFileDialog.open();
    } else {
        exportUstxTo(ctx, destination);
    }
}

function exportUstxTo(ctx, destination) {
    const host = ctx.window;
    if (!destination || !destination.toString().length)
        return;
    const requests = [];
    for (let index = 0; index < ctx.utterances.count; ++index)
        requests.push(host.buildSynthesisRequest(ctx.utterances.get(index)));
    host.appBackend.exportUstx(destination, host.projectData(), requests);
}

function diagnosticContext(ctx) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    if (!utterances.count)
        return {};
    const item = host.current();
    const context = {
        voicebank_id: item.voicebankId || "",
        model_id: host.normalizeModelId(item.modelId, item.language || "ja"),
        alias_policy: host.normalizeAliasPolicy(item.aliasPolicy),
        renderer: String(item.renderer || ""),
        resampler: String(item.resampler || ""),
        wavtool: String(item.wavtool || ""),
        flag_entries: FlagUtils.decodeEntries(item.flagEntriesJson),
        tone: item.tone || "",
        color: item.color || "",
        mora_duration_ms: item.moraDuration,
        pause_duration_ms: item.pauseDuration,
        leading_preutterance_ms: item.leadingPreutterance,
        intonation_strength: item.intonation,
        apply_pitch: item.applyPitch,
        unit_overrides: host.decodeSequence(item.phonemeOverridesJson)
    };
    host.addSynthesisSettings(context);
    return context;
}

function exportDiagnosticsTo(ctx, destination) {
    const host = ctx.window;
    if (!destination || !destination.toString().length)
        return;
    const success = host.appBackend.exportDiagnosticReport(
            destination, diagnosticContext(ctx));
    ctx.dialogs.diagnosticResultDialog.title = host.translator.tr(
            success ? "diagnostics.successTitle" : "diagnostics.errorTitle");
    ctx.dialogs.diagnosticResultDialog.text = success
            ? host.translator.tr("diagnostics.success")
            : host.appBackend.error;
    ctx.dialogs.diagnosticResultDialog.open();
}

function saveProjectTo(ctx, destination) {
    const host = ctx.window;
    if (!destination || !destination.toString().length)
        return;
    const saved = host.appBackend.saveProject(destination, host.projectData());
    if (!saved) {
        host.closeAfterProjectSave = false;
        host.loadAfterProjectSave = false;
        clearPendingProjectLoad(ctx);
        ctx.dialogs.projectSaveErrorDialog.text = host.translator.tr(
                "main.projectSaveError", host.displayPath(destination));
        ctx.dialogs.projectSaveErrorDialog.open();
        return;
    }
    host.projectFile = destination;
    host.appBackend.rememberRecentProject(destination);
    host.endHistoryGesture();
    host.savedProjectFingerprint = host.editableFingerprint();
    host.projectDirty = false;
    if (host.closeAfterProjectSave) {
        host.closeAfterProjectSave = false;
        host.quitWithoutWarning();
        return;
    }
    if (host.loadAfterProjectSave) {
        host.loadAfterProjectSave = false;
        finishPendingProjectLoad(ctx, false);
    }
}

function cancelProjectSave(ctx) {
    const host = ctx.window;
    host.closeAfterProjectSave = false;
    host.loadAfterProjectSave = false;
    clearPendingProjectLoad(ctx);
}

// 未保存の変更があるときは、読み込みの前に保存するか尋ねる。
function requestProjectLoad(ctx, source) {
    const host = ctx.window;
    if (!source || !source.toString().length || host.appBackend.busy || host.batchExportActive)
        return;
    if (!host.projectDirty) {
        loadProjectFrom(ctx, source);
        return;
    }
    host.pendingProjectSource = source;
    host.pendingProjectData = null;
    ctx.dialogs.projectOpenWarningDialog.open();
}

function requestPickedProject(ctx, project) {
    const host = ctx.window;
    if (!project)
        return;
    if (!host.projectDirty) {
        applyLoadedProject(ctx, project);
        return;
    }
    host.pendingProjectSource = "";
    host.pendingProjectData = project;
    ctx.dialogs.projectOpenWarningDialog.open();
}

function clearPendingProjectLoad(ctx) {
    const host = ctx.window;
    host.pendingProjectSource = "";
    host.pendingProjectData = null;
    host.pendingNewProject = false;
}

function requestNewProject(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    if (!host.projectDirty) {
        newProject(ctx);
        return;
    }
    clearPendingProjectLoad(ctx);
    host.pendingNewProject = true;
    ctx.dialogs.projectOpenWarningDialog.open();
}

function newProject(ctx) {
    const host = ctx.window;
    host.projectDirty = false;
    host.clearPlayback();
    host.clearSynthesisView();
    ctx.utterances.clear();
    host.projectFile = "";
    host.addUtterance(false);
    host.resetHistory(false);
}

function cancelPendingProjectLoad(ctx) {
    if (ctx.window.loadAfterProjectSave)
        return;
    clearPendingProjectLoad(ctx);
}

// 保留していた読み込みを実行する。closeDialogは確認ダイアログを閉じるか。
function finishPendingProjectLoad(ctx, closeDialog) {
    const host = ctx.window;
    const source = host.pendingProjectSource;
    const project = host.pendingProjectData;
    const createNew = host.pendingNewProject;
    clearPendingProjectLoad(ctx);
    if (closeDialog)
        ctx.dialogs.projectOpenWarningDialog.close();
    if (createNew)
        newProject(ctx);
    else if (project)
        applyLoadedProject(ctx, project);
    else if (source.toString().length)
        loadProjectFrom(ctx, source);
}

function saveAndContinueProjectLoad(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    host.loadAfterProjectSave = true;
    ctx.dialogs.projectOpenWarningDialog.close();
    saveCurrentProject(ctx);
}

function loadProjectFrom(ctx, source) {
    const host = ctx.window;
    if (!source || !source.toString().length || host.appBackend.busy || host.batchExportActive)
        return;
    const project = host.appBackend.loadProject(source);
    if (!project || project._error !== undefined) {
        ctx.dialogs.projectLoadErrorDialog.text = project && project._error !== undefined
                ? String(project._error) : host.translator.tr("main.projectLoadError");
        ctx.dialogs.projectLoadErrorDialog.open();
        return;
    }
    applyLoadedProject(ctx, project, source);
}

function openProject(ctx) {
    const host = ctx.window;
    if (host.appBackend.busy || host.batchExportActive)
        return;
    if (ctx.platform.hasNativeFileDialog)
        ctx.dialogs.projectOpenDialog.open();
    else
        host.appBackend.beginOpenProject();
}

function applyLoadedProject(ctx, project, source) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    const editorContent = ctx.editorContent;
    if (!project || project.utterances === undefined || project.utterances === null) {
        ctx.dialogs.projectLoadErrorDialog.text = host.translator.tr("main.projectNoUtterances");
        ctx.dialogs.projectLoadErrorDialog.open();
        return;
    }
    const loadedUtterances = host.copySequence(project.utterances);
    const missingVoicebanks = ProjectIO.missingVoicebanks(loadedUtterances, host);

    host.projectDirty = false;
    host.clearPlayback();
    host.clearSynthesisView();
    utterances.clear();
    const projectFormatVersion = Number(project.format_version) || 1;
    const analysisContext = ProjectIO.analysisInputContext(host, ctx.qt.application.version);
    for (let index = 0; index < loadedUtterances.length; ++index) {
        const saved = loadedUtterances[index] || {};
        const voicebankId = String(saved.voicebank_id || "");
        const id = host.nextUtteranceId;
        host.nextUtteranceId = id + 1;
        utterances.append(ProjectIO.utteranceFromSaved(saved, {
            host: host,
            voicebank: host.voicebankById(voicebankId),
            id: id,
            formatVersion: projectFormatVersion,
            analysisContext: analysisContext
        }));
    }
    host.flagRevision += 1;
    if (missingVoicebanks.length)
        ctx.qt.callLater(function() { showMissingVoicebanks(ctx, missingVoicebanks); });

    host.projectDirty = false;
    host.projectFile = source || "";
    if (source && source.toString().length)
        host.appBackend.rememberRecentProject(source);

    if (!utterances.count) {
        host.selectedIndex = 0;
        UtteranceEdit.clearEditors(host.editContext);
        host.resetHistory(false);
        return;
    }
    host.selectedIndex = Math.max(0, Math.min(Number(project.selected_index) || 0, utterances.count - 1));
    host.selectUtterance(host.selectedIndex);
    if (host.intonationLab) {
        const next = host.intonationLabFirstIncomplete();
        if (next >= 0) {
            host.selectedIndex = next;
            host.prepareIntonationLabEntry(next);
        } else {
            host.intonationLabStatus = "全ての例文を書き出しました。";
        }
    } else {
        for (let index = 0; index < utterances.count; ++index) {
            const item = utterances.get(index);
            // 解析キャッシュを使えた発話は読みが入っている。解析し直すと自動抑揚が消える。
            if (item.content.trim() && !item.reading.length)
                host.analyzeUtterance(index);
        }
    }
    editorContent.utteranceList.positionViewAtIndex(host.selectedIndex, ctx.listContain);
    host.resetHistory(false);
}

function showMissingVoicebanks(ctx, ids) {
    const host = ctx.window;
    if (!ids.length)
        return;
    ctx.dialogs.missingVoicebankDialog.text = host.translator.tr(
            "main.missingVoicebanks", ids.join("\n"));
    ctx.dialogs.missingVoicebankDialog.open();
}

function reanalyzeAll(ctx) {
    const host = ctx.window;
    const utterances = ctx.utterances;
    host.clearPlayback();
    for (let index = 0; index < utterances.count; ++index) {
        const item = utterances.get(index);
        utterances.setProperty(index, "reading", "");
        utterances.setProperty(index, "moraeJson", "[]");
        utterances.setProperty(index, "phonemeOverridesJson", "[]");
        if (item.content.trim())
            host.analyzeUtterance(index);
    }
    if (utterances.count)
        host.selectUtterance(host.selectedIndex);
}
