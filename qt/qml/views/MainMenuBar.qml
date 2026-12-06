import QtQuick
import QtQuick.Controls
import UtauTTS.Platform 1.0

MenuBar {
    id: root
    required property var host
    visible: !root.host.mobileLayout
    height: visible ? implicitHeight : 0

    function menuIndexAfter(menu, submenu) {
        for (let index = 0; index < menu.count; ++index) {
            if (menu.menuAt(index) === submenu)
                return index + 1;
        }
        return menu.count;
    }

    Menu {
        id: fileMenu
        title: root.host.translator.tr("menu.file")
        MenuItem {
            text: root.host.translator.tr("menu.file.new")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive
            onTriggered: root.host.requestNewProject()
        }
        MenuItem {
            text: root.host.translator.tr("menu.file.open")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive
            onTriggered: root.host.openProject()
        }
        Menu {
            id: recentProjectsMenu
            title: root.host.translator.tr("menu.file.recent")

            Instantiator {
                model: root.host.appBackend.recentProjects
                delegate: MenuItem {
                    required property string modelData
                    text: root.host.recentProjectLabel(modelData)
                    enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                    ToolTip.visible: hovered
                    ToolTip.text: modelData
                    ToolTip.delay: 500
                    onTriggered: root.host.loadRecentProject(modelData)
                }
                onObjectAdded: (index, object) => recentProjectsMenu.insertItem(index, object)
                onObjectRemoved: (index, object) => recentProjectsMenu.removeItem(object)
            }

            MenuItem {
                text: root.host.translator.tr("menu.file.recent.empty")
                enabled: false
                visible: root.host.appBackend.recentProjects.length === 0
            }
            MenuSeparator {}
            MenuItem {
                text: root.host.translator.tr("menu.file.recent.clear")
                enabled: root.host.appBackend.recentProjects.length > 0
                onTriggered: root.host.appBackend.clearRecentProjects()
            }
        }
        MenuSeparator {}
        MenuItem {
            text: root.host.translator.tr("menu.file.save")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive
            onTriggered: root.host.saveCurrentProject()
        }
        MenuItem {
            text: root.host.translator.tr("menu.file.saveAs")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive
            onTriggered: root.host.openProjectSaveDialog()
        }
        MenuSeparator {}
        Menu {
            id: exportMenu
            title: root.host.translator.tr("menu.file.export")
            MenuItem {
                text: root.host.translator.tr("menu.file.saveWav")
                enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive && root.host.current().reading.length > 0
                onTriggered: root.host.saveCurrentAudio()
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.saveAllWav")
                enabled: !root.host.appBackend.busy && !root.host.batchExportActive && root.host.hasPlayableTextFrom(0)
                onTriggered: root.host.openSaveAllDialog()
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.saveWavWithSidecars")
                enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive && root.host.current().reading.length > 0
                onTriggered: root.host.saveCurrentAudio(true)
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.saveAllWavWithSidecars")
                enabled: !root.host.appBackend.busy && !root.host.batchExportActive && root.host.hasPlayableTextFrom(0)
                onTriggered: root.host.openSaveAllDialog(true)
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.saveToExportDirectory")
                visible: Platform.hasNativeFileDialog
                height: visible ? implicitHeight : 0
                enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive && root.host.current().reading.length > 0
                onTriggered: root.host.exportCurrentAudio()
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.saveAllToExportDirectory")
                visible: Platform.hasNativeFileDialog
                height: visible ? implicitHeight : 0
                enabled: !root.host.appBackend.busy && !root.host.batchExportActive && root.host.hasPlayableTextFrom(0)
                onTriggered: root.host.exportAllAudio()
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.exportUstx")
                enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive
                onTriggered: root.host.openUstxExportDialog()
            }
            // VOICEVOXのトークだけを読み書きする。ブラウザ版はローカルファイルを扱えないので出さない。
            MenuItem {
                objectName: "vvprojImportMenuItem"
                text: root.host.translator.tr("menu.file.importVvproj")
                visible: Platform.hasNativeFileDialog
                height: visible ? implicitHeight : 0
                enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                onTriggered: root.host.openVvprojImportDialog()
            }
            MenuItem {
                objectName: "vvprojExportMenuItem"
                text: root.host.translator.tr("menu.file.exportVvproj")
                visible: Platform.hasNativeFileDialog
                height: visible ? implicitHeight : 0
                enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive
                onTriggered: root.host.openVvprojExportDialog()
            }
            // exoの書き出しはネイティブのファイルダイアログがある環境だけ（末尾に足す）。
            MenuSeparator {
                visible: Platform.hasNativeFileDialog
                height: visible ? implicitHeight : 0
            }
            Instantiator {
                model: Platform.hasNativeFileDialog ? ["selected", "all"] : []
                delegate: MenuItem {
                    required property string modelData
                    text: modelData === "selected"
                          ? root.host.translator.tr("menu.file.exportExo")
                          : root.host.translator.tr("menu.file.exportAllExo")
                    enabled: modelData === "selected"
                             ? (utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive && root.host.current().reading.length > 0)
                             : (!root.host.appBackend.busy && !root.host.batchExportActive && root.host.hasPlayableTextFrom(0))
                    onTriggered: root.host.openDragExportDialog(modelData === "selected")
                }
                onObjectAdded: (index, object) => exportMenu.addItem(object)
                onObjectRemoved: (index, object) => exportMenu.removeItem(object)
            }
        }
        Menu {
            id: voicebankMenu
            title: root.host.translator.tr("menu.file.voicebanks")
            MenuItem {
                text: root.host.translator.tr("menu.file.addVoicebank")
                enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                onTriggered: root.host.addVoicebanks()
            }
            MenuItem {
                text: root.host.translator.tr("menu.file.reloadVoicebanks")
                enabled: !root.host.appBackend.busy
                onTriggered: root.host.reloadVoicebanks()
            }
            MenuSeparator {}
            // 音源フォルダを開く操作はWeb以外（「音源を追加」の次）。
            Instantiator {
                model: Platform.isWeb ? 0 : 1
                delegate: MenuItem {
                    text: root.host.translator.tr("menu.file.openVoiceDirectory")
                    enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                    onTriggered: root.host.appBackend.openVoiceDirectory()
                }
                onObjectAdded: (index, object) => voicebankMenu.insertItem(1, object)
                onObjectRemoved: (index, object) => voicebankMenu.removeItem(object)
            }
        }
        // resamplers/・wavtools/はWebにないので、レンダラーのメニューもWeb以外。
        Instantiator {
            model: Platform.isWeb ? 0 : 1
            delegate: Menu {
                objectName: "rendererMenu"
                title: root.host.translator.tr("menu.file.renderers")
                MenuItem {
                    text: root.host.translator.tr("menu.file.openResamplersDirectory")
                    enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                    onTriggered: root.host.appBackend.openToolDirectory("resamplers")
                }
                MenuItem {
                    text: root.host.translator.tr("menu.file.openWavtoolsDirectory")
                    enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                    onTriggered: root.host.appBackend.openToolDirectory("wavtools")
                }
                MenuSeparator {}
                MenuItem {
                    text: root.host.translator.tr("menu.file.reloadRenderers")
                    enabled: !root.host.appBackend.busy && !root.host.batchExportActive
                    onTriggered: root.host.reloadRenderers()
                }
            }
            onObjectAdded: (index, object) => fileMenu.insertMenu(root.menuIndexAfter(fileMenu, voicebankMenu), object)
            onObjectRemoved: (index, object) => fileMenu.removeMenu(object)
        }
        MenuSeparator {
            visible: Platform.isDesktop
            height: visible ? implicitHeight : 0
        }
        Instantiator {
            model: Platform.isDesktop ? 1 : 0
            delegate: MenuItem {
                text: root.host.translator.tr("menu.file.quit")
                onTriggered: Qt.quit()
            }
            onObjectAdded: (index, object) => fileMenu.addItem(object)
            onObjectRemoved: (index, object) => fileMenu.removeItem(object)
        }
    }
    Menu {
        title: root.host.translator.tr("menu.edit")
        MenuItem {
            text: root.host.translator.tr("menu.edit.undo")
            enabled: root.host.canUndo && !root.host.appBackend.busy && !root.host.batchExportActive
                     && !root.host.playbackQueueActive
            onTriggered: root.host.undo()
        }
        MenuItem {
            text: root.host.translator.tr("menu.edit.redo")
            enabled: root.host.canRedo && !root.host.appBackend.busy && !root.host.batchExportActive
                     && !root.host.playbackQueueActive
            onTriggered: root.host.redo()
        }
    }
    Menu {
        title: root.host.translator.tr("menu.playback")
        MenuItem {
            text: root.host.translator.tr("menu.playback.current")
            enabled: utterances.count > 0 && !root.host.appBackend.busy && !root.host.batchExportActive
                     && !root.host.playbackQueueActive && root.host.current().reading.length > 0
            onTriggered: root.host.synthesizeCurrent()
        }
        MenuItem {
            text: root.host.translator.tr("menu.playback.all")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive && !root.host.playbackQueueActive
                     && root.host.hasPlayableTextFrom(0)
            onTriggered: root.host.startPlaybackQueue(0)
        }
        MenuItem {
            text: root.host.translator.tr("menu.playback.fromSelected")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive && !root.host.playbackQueueActive
                     && root.host.hasPlayableTextFrom(root.host.selectedIndex)
            onTriggered: root.host.startPlaybackQueue(root.host.selectedIndex)
        }
        MenuSeparator {}
        MenuItem {
            text: root.host.translator.tr("menu.playback.replay")
            enabled: !root.host.appBackend.busy && !root.host.batchExportActive && !root.host.playbackQueueActive
                     && root.host.hasCachedAudio()
            onTriggered: root.host.replayCachedAudio()
        }
    }
    Menu {
        title: root.host.translator.tr("menu.settings")
        MenuItem {
            text: root.host.translator.tr("menu.settings.settings")
            onTriggered: root.host.openSettings()
        }
        MenuItem {
            text: root.host.translator.tr("menu.settings.dictionary")
            onTriggered: root.host.openDictionarySettings()
        }
    }
    Menu {
        title: root.host.translator.tr("menu.help")
        MenuItem {
            text: root.host.translator.tr("menu.help.about")
            onTriggered: {
                if (!root.host.appBackend.showNativeAboutDialog())
                    root.host.menuDialogs.about.open();
            }
        }
        MenuItem {
            text: root.host.translator.tr("menu.help.repository")
            onTriggered: Qt.openUrlExternally(root.host.repositoryUrl)
        }
        MenuItem {
            text: root.host.translator.tr("menu.help.license")
            onTriggered: root.host.openLicense()
        }
        MenuItem {
            text: root.host.translator.tr("menu.help.voicebankDetails")
            enabled: root.host.appBackend.voicebanks.length > 0
            onTriggered: root.host.showVoicebankDetails()
        }
        MenuItem {
            text: root.host.translator.tr("menu.help.exportDiagnostics")
            onTriggered: {
                const destination = root.host.appBackend.defaultSaveFile("utautts-diagnostics.json");
                if (Platform.hasNativeFileDialog) {
                    diagnosticSaveDialog.currentFile = destination;
                    diagnosticSaveDialog.open();
                } else {
                    root.host.exportDiagnosticsTo(destination);
                }
            }
        }
    }
}
