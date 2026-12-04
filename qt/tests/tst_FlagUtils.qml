import QtQuick
import QtTest
import "../qml/FlagUtils.js" as FlagUtils

TestCase {
    name: "FlagUtils"

    readonly property var sampleDescriptors: [
        { flag: "g", name: "Gender", type: "numerical", min: -100, max: 100, default: 0, scope: "frame" },
        { flag: "B", name: "Breathiness", type: "numerical", min: 0, max: 100, default: 50, scope: "frame" },
        { flag: "Mt", name: "Tension", type: "numerical", min: -100, max: 100, default: 0, aliases: ["Ht"], scope: "frame" },
        { flag: "P", name: "Peak Compressor", type: "numerical", min: 0, max: 100, default: 0, scope: "phrase" },
        { flag: "e", name: "Stretch", type: "toggle", scope: "frame" },
        { flag: "X", name: "Mode", type: "options", options: ["", "X1", "X2"], scope: "frame" }
    ]

    function test_numericalReadWriteAndResetToInitial() {
        compare(FlagUtils.valueFor([], sampleDescriptors[0], []), 0);
        compare(FlagUtils.valueFor([], sampleDescriptors[1], []), 50);

        let entries = FlagUtils.setNumerical([], sampleDescriptors[0], -10, []);
        compare(FlagUtils.formatEntries(entries), "g-10");
        entries = FlagUtils.setNumerical(entries, sampleDescriptors[2], 25, []);
        compare(FlagUtils.formatEntries(entries), "g-10Mt25");
        compare(FlagUtils.valueFor(entries, sampleDescriptors[0], []), -10);
        compare(FlagUtils.isModified(entries, sampleDescriptors[0], []), true);

        // 初期値へ戻すとエントリから消え、他のフラグは残る。
        entries = FlagUtils.setNumerical(entries, sampleDescriptors[0], 0, []);
        compare(FlagUtils.formatEntries(entries), "Mt25");
        compare(FlagUtils.isModified(entries, sampleDescriptors[0], []), false);

        // ユニット側で発話の初期値 (g-10) から明示的に 0 へ変えると g0 を保持する。
        const utteranceBase = [{ key: "g", value: -10, raw_value: "-10", has_value: true }];
        let unit = FlagUtils.setNumerical([], sampleDescriptors[0], 0, utteranceBase);
        compare(FlagUtils.formatEntries(unit), "g0");
        compare(FlagUtils.valueFor(unit, sampleDescriptors[0], utteranceBase), 0);
        // 発話と同じ -10 へ戻すとユニット側の差分が消える。
        unit = FlagUtils.setNumerical(unit, sampleDescriptors[0], -10, utteranceBase);
        compare(FlagUtils.formatEntries(unit), "");
    }

    function test_aliasResolutionAndUnknownPreservation() {
        const entries = [{ key: "Ht", value: 20, raw_value: "+20", has_value: true }];
        compare(FlagUtils.valueFor(entries, sampleDescriptors[2], []), 20);
        const merged = FlagUtils.mergeLayers(sampleDescriptors, [
            entries,
            [{ key: "Mt", value: -15, raw_value: "-15", has_value: true }]
        ]);
        compare(FlagUtils.formatEntries(merged), "Mt-15");
    }

    // QML の list<var> は C++ の QVariantList と同じく Array.isArray が false になる。
    property list<var> sequenceEntries: [{ key: "g", value: -5, raw_value: "-5", has_value: true }]

    function test_normalizeEntriesAcceptsSequence() {
        verify(!Array.isArray(sequenceEntries));
        compare(FlagUtils.formatEntries(FlagUtils.normalizeEntries(sequenceEntries)), "g-5");
        compare(FlagUtils.formatEntries(FlagUtils.mergeLayers(sampleDescriptors, [sequenceEntries])), "g-5");
    }

    function test_toggleOptionsScopeAndSanitize() {
        let entries = FlagUtils.setToggle([], sampleDescriptors[4], true, []);
        compare(FlagUtils.formatEntries(entries), "e");
        compare(FlagUtils.valueFor(entries, sampleDescriptors[4], []), true);
        entries = FlagUtils.setToggle(entries, sampleDescriptors[4], false, []);
        compare(FlagUtils.formatEntries(entries), "");

        entries = FlagUtils.setOption([], sampleDescriptors[5], 2, []);
        compare(FlagUtils.formatEntries(entries), "X2");
        compare(FlagUtils.valueFor(entries, sampleDescriptors[5], []), 2);
        entries = FlagUtils.setOption(entries, sampleDescriptors[5], 0, []);
        compare(FlagUtils.formatEntries(entries), "");

        const frameOnly = FlagUtils.filterDescriptorsByScope(sampleDescriptors, "frame");
        verify(frameOnly.every(d => d.flag !== "P"));
        compare(FlagUtils.sanitizeFlags(" g-5 \t Mt+20\n"), "g-5Mt+20");
        compare(FlagUtils.sanitizeFlags('g5"&echo X&"'), "g5echoX");
    }

    function test_optionsWithSeparateFlagNames() {
        const stretch = { flag: "e", name: "Stretch", type: "options", options: ["", "e", "E"], scope: "frame" };
        compare(FlagUtils.descriptorKeys(stretch), ["e", "E"]);
        let entries = FlagUtils.setOption([{ key: "g", value: 5, raw_value: "5", has_value: true }], stretch, 2, []);
        compare(FlagUtils.formatEntries(entries), "g5E");
        compare(FlagUtils.valueFor(entries, stretch, []), 2);
        entries = FlagUtils.setOption(entries, stretch, 1, []);
        compare(FlagUtils.formatEntries(entries), "g5e");
        entries = FlagUtils.setOption(entries, stretch, 0, []);
        compare(FlagUtils.formatEntries(entries), "g5");
    }
}
