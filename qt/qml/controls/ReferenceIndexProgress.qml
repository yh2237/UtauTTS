pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ColumnLayout {
    id: root
    required property var backend
    required property var translator
    property bool compact: false
    spacing: Theme.spacing
    visible: activeJobsModel.count > 0 || backend.referenceIndexBuilding

    ListModel { id: activeJobsModel }

    function syncActiveJobs() {
        const jobs = (backend.referenceIndexJobs || []).filter(
                job => job.state === "queued" || job.state === "building");
        const activeIds = new Set(jobs.map(job => String(job.id)));
        for (let i = activeJobsModel.count - 1; i >= 0; --i) {
            if (!activeIds.has(activeJobsModel.get(i).jobId))
                activeJobsModel.remove(i);
        }
        for (const job of jobs) {
            const jobId = String(job.id);
            const voicebankId = String(job.voicebank_id || job.voicebank || "");
            let name = voicebankId;
            for (const bank of backend.voicebanks || []) {
                if (String(bank.id) === voicebankId) {
                    name = String(bank.name || voicebankId);
                    break;
                }
            }
            const stage = String(job.stage || "");
            const progress = Number(job.progress || 0);
            let row = -1;
            for (let i = 0; i < activeJobsModel.count; ++i) {
                if (activeJobsModel.get(i).jobId === jobId) {
                    row = i;
                    break;
                }
            }
            if (row < 0) {
                activeJobsModel.append({jobId: jobId, name: name,
                                        stage: stage, progress: progress});
                continue;
            }
            const current = activeJobsModel.get(row);
            if (current.name !== name)
                activeJobsModel.setProperty(row, "name", name);
            if (current.stage !== stage)
                activeJobsModel.setProperty(row, "stage", stage);
            if (current.progress !== progress)
                activeJobsModel.setProperty(row, "progress", progress);
        }
    }

    Component.onCompleted: syncActiveJobs()
    Connections {
        target: root.backend
        function onReferenceIndexChanged() { root.syncActiveJobs(); }
        function onMetadataChanged() { root.syncActiveJobs(); }
    }

    component LabeledProgressBar: Item {
        id: barContainer
        property alias from: bar.from
        property alias to: bar.to
        property alias value: bar.value
        property alias indeterminate: bar.indeterminate
        property string text: ""
        implicitHeight: bar.implicitHeight

        ProgressBar {
            id: bar
            anchors.fill: parent
        }

        Label {
            id: baseText
            anchors.centerIn: parent
            text: barContainer.text
            font.pixelSize: Theme.fontSmall
            color: Theme.windowText
            visible: !bar.indeterminate && barContainer.text.length > 0
        }

        Item {
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: Math.round(bar.visualPosition * parent.width)
            clip: true
            visible: !bar.indeterminate && barContainer.text.length > 0

            Label {
                x: baseText.x
                anchors.verticalCenter: parent.verticalCenter
                text: barContainer.text
                font.pixelSize: Theme.fontSmall
                color: Theme.selectionText
            }
        }
    }

    Repeater {
        model: activeJobsModel
        delegate: RowLayout {
            required property string jobId
            required property string name
            required property string stage
            required property real progress
            Layout.fillWidth: true
            spacing: Theme.spacingMedium
            Label {
                Layout.preferredWidth: root.compact ? 120 : 160
                text: name
                elide: Text.ElideRight
            }
            Label {
                Layout.preferredWidth: root.compact ? 70 : 90
                text: stage ? root.translator.tr("settings.referenceIndexes.stage." + stage) : ""
                elide: Text.ElideRight
            }
            LabeledProgressBar {
                Layout.fillWidth: true
                from: 0
                to: 1
                value: progress
                text: Math.round(progress * 100) + "%"
            }
            Button {
                text: root.translator.tr("settings.referenceIndexes.cancel")
                onClicked: root.backend.cancelReferenceIndex(jobId)
            }
        }
    }
    RowLayout {
        Layout.fillWidth: true
        spacing: Theme.spacingMedium
        visible: root.backend.referenceIndexBuilding && activeJobsModel.count === 0
        Label {
            Layout.preferredWidth: root.compact ? 120 : 160
            text: root.translator.tr("settings.referenceIndexes.title")
        }
        LabeledProgressBar {
            Layout.fillWidth: true
            from: 0
            to: 1
            value: root.backend.referenceIndexProgress
            text: Math.round(root.backend.referenceIndexProgress * 100) + "%"
        }
    }
}
