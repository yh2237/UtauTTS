cmake_minimum_required(VERSION 3.21)

set(UTAUTTS_APPINFO_FILE "${CMAKE_CURRENT_LIST_DIR}/../internal/appinfo/appinfo.json")
file(READ "${UTAUTTS_APPINFO_FILE}" UTAUTTS_APPINFO_JSON)
string(JSON UTAUTTS_APP_NAME GET "${UTAUTTS_APPINFO_JSON}" name)
string(JSON UTAUTTS_APP_VERSION GET "${UTAUTTS_APPINFO_JSON}" version)
string(JSON UTAUTTS_UPDATE_SCHEMA GET "${UTAUTTS_APPINFO_JSON}" update_schema)
string(JSON UTAUTTS_MIGRATION_SCHEMA GET "${UTAUTTS_APPINFO_JSON}" migration_schema)
string(JSON UTAUTTS_APP_ORGANIZATION GET "${UTAUTTS_APPINFO_JSON}" organization)
string(JSON UTAUTTS_APP_REPOSITORY GET "${UTAUTTS_APPINFO_JSON}" repository)
string(REGEX REPLACE "^v([0-9]+\\.[0-9]+\\.[0-9]+).*$" "\\1" UTAUTTS_CMAKE_VERSION "${UTAUTTS_APP_VERSION}")
project(UtauTTSQt VERSION ${UTAUTTS_CMAKE_VERSION} LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)

if(EMSCRIPTEN)
    find_package(Qt6 6.5 REQUIRED COMPONENTS Quick QuickControls2 QuickControls2Fusion Widgets LinguistTools)
else()
    find_package(Qt6 6.5 REQUIRED COMPONENTS Quick QuickControls2 Multimedia Concurrent Widgets LinguistTools)
endif()
qt_standard_project_setup(REQUIRES 6.5)
qt_policy(SET QTP0004 NEW)

if(ANDROID)
    set(UTAUTTS_NATIVE_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../build/android-runtime/lib/arm64-v8a" CACHE PATH "Directory containing Android arm64 native libraries")
    set(UTAUTTS_ANDROID_PACKAGE_SOURCE_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../android" CACHE PATH "Android package source directory")
    set(UTAUTTS_ANDROID_RUNTIME_ID "dev" CACHE STRING "Identifier of the packaged Android runtime assets")
else()
    set(UTAUTTS_NATIVE_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../build/native" CACHE PATH "Directory containing utautts_native shared library")
endif()

set(UTAUTTS_ICON_FILE "${CMAKE_CURRENT_SOURCE_DIR}/../icons/utautts.ico")
if(WIN32)
    if(NOT EXISTS "${UTAUTTS_ICON_FILE}")
        message(WARNING "${UTAUTTS_ICON_FILE} was not found. Add the Windows application icon to the icons directory.")
    endif()
    configure_file(
        "${CMAKE_CURRENT_SOURCE_DIR}/utautts.rc.in"
        "${CMAKE_CURRENT_BINARY_DIR}/utautts.rc"
        @ONLY
    )
endif()

qt_add_executable(utautts
    src/main.cpp
    src/backend.cpp
    src/backend.h
    src/backend_internal.h
    src/backend_settings.cpp
    src/backend_engine.cpp
    src/backend_voicebank.cpp
    src/backend_export.cpp
    src/backend_update.cpp
    src/backend_dictionary.cpp
    src/backend_log.cpp
    src/selftest.cpp
    src/selftest.h
    src/startuptrace.h
    src/utautts_abi.h
    src/platform/engine.h
    src/platform/host.h
    src/platform/media.h
    src/platform/platform.h
)

if(CMAKE_SYSTEM_NAME STREQUAL "Linux")
    set(utautts_media_sources src/platform/media_devices.cpp src/platform/media_audiosink.cpp)
else()
    set(utautts_media_sources src/platform/media_devices.cpp src/platform/media_native.cpp)
endif()
if(EMSCRIPTEN)
    target_sources(utautts PRIVATE src/platform/engine_wasm.cpp src/platform/host_wasm.cpp src/platform/media_wasm.cpp)
else()
    target_sources(utautts PRIVATE src/platform/engine_native.cpp src/platform/host_native.cpp ${utautts_media_sources})
endif()
target_sources(utautts PRIVATE src/platform/media_register.cpp src/platform/platform.cpp)
if(ANDROID)
    target_sources(utautts PRIVATE src/platform/android_platform.cpp src/platform/android_platform.h)
endif()

if(WIN32)
    target_sources(utautts PRIVATE "${CMAKE_CURRENT_BINARY_DIR}/utautts.rc")
    set_target_properties(utautts PROPERTIES WIN32_EXECUTABLE TRUE)
elseif(APPLE)
    set_target_properties(utautts PROPERTIES
        MACOSX_BUNDLE TRUE
        MACOSX_RPATH TRUE
        BUILD_RPATH "${UTAUTTS_NATIVE_DIR}"
        INSTALL_RPATH "@loader_path/../Frameworks"
    )
elseif(EMSCRIPTEN)
    add_custom_command(OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/wasm-host.stamp"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/index.html"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/engine-loader.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/engine-worker.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/config.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/asset-paths.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/bootstrap.js"
            "$<TARGET_FILE_DIR:utautts>"
        COMMAND ${CMAKE_COMMAND} -E touch "${CMAKE_CURRENT_BINARY_DIR}/wasm-host.stamp"
        DEPENDS
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/index.html"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/engine-loader.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/engine-worker.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/config.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/asset-paths.js"
            "${CMAKE_CURRENT_SOURCE_DIR}/wasm/bootstrap.js"
        VERBATIM)
    add_custom_target(copy_wasm_host ALL DEPENDS "${CMAKE_CURRENT_BINARY_DIR}/wasm-host.stamp")
    add_dependencies(utautts copy_wasm_host)
else()
    set_target_properties(utautts PROPERTIES RUNTIME_OUTPUT_DIRECTORY "${CMAKE_CURRENT_BINARY_DIR}/app")
    set_target_properties(utautts PROPERTIES BUILD_RPATH "$ORIGIN;${UTAUTTS_NATIVE_DIR}" INSTALL_RPATH "$ORIGIN;$ORIGIN/lib")
endif()

set_source_files_properties(qml/UnitOverrides.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/MoraPositions.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/QmlCore.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/UtteranceCore.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/UtteranceData.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/ProjectIO.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/SynthesisRequest.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/SettingsIO.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/EditorValues.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/HistoryCore.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/IntonationLab.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/SelfTest.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/FlagUtils.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/UpdateCheck.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/UtteranceEdit.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/ProjectFlow.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/SynthesisFlow.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/EditorCanvas.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/EditorCommon.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/EditorTiming.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/PitchPainter.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/PhonemeData.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/PhonemeGestures.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/editors/PhonemePainter.js PROPERTIES QT_QML_SKIP_QMLDIR_ENTRY TRUE)
set_source_files_properties(qml/Theme.qml PROPERTIES QT_QML_SINGLETON_TYPE TRUE)
qt_add_qml_module(utautts
    URI UtauTTS
    VERSION 1.0
    QML_FILES
        qml/Main.qml
        qml/views/MainDialogs.qml
        qml/views/MainMenuBar.qml
        qml/views/MobileChrome.qml
        qml/views/UnsavedChangesDialog.qml
        qml/AppCore.qml
        qml/Theme.qml
        qml/UnitOverrides.js
        qml/MoraPositions.js
        qml/QmlCore.js
        qml/UtteranceCore.js
    qml/UtteranceData.js
    qml/ProjectIO.js
    qml/SynthesisRequest.js
    qml/SettingsIO.js
    qml/SettingsDraft.qml
    qml/SettingValue.qml
        qml/EditorValues.js
        qml/HistoryCore.js
        qml/IntonationLab.js
        qml/SelfTest.js
        qml/FlagUtils.js
        qml/UpdateCheck.js
        qml/UtteranceEdit.js
        qml/ProjectFlow.js
        qml/SynthesisFlow.js
        qml/Translator.qml
        qml/shell/AdaptiveDialogWindow.qml
        qml/shell/SettingsWindow.qml
        qml/shell/DictionaryWindow.qml
        qml/shell/LicenseWindow.qml
        qml/shell/VoicebankDetailsWindow.qml
        qml/shell/OnboardingWindow.qml
        qml/shell/SynthesisLogWindow.qml
        qml/shell/DragSourceWindow.qml
        qml/views/EditorContent.qml
        qml/views/EditorParameters.qml
        qml/views/TachiePanel.qml
        qml/views/SynthesisLogContent.qml
        qml/views/LicenseContent.qml
        qml/views/OnboardingContent.qml
        qml/views/DictionaryContent.qml
        qml/views/VoicebankDetailsContent.qml
        qml/views/SettingsContent.qml
        qml/controls/WindowHeader.qml
        qml/controls/MobilePageDialog.qml
        qml/controls/SettingsResetButton.qml
        qml/controls/IconButton.qml
        qml/controls/TabFrame.qml
        qml/controls/SettingsTabs.qml
        qml/controls/SettingsSection.qml
        qml/controls/ColumnHeader.qml
        qml/controls/DataTable.qml
        qml/controls/AccentRoundButton.qml
        qml/controls/DocumentTabButton.qml
        qml/controls/DocumentFrame.qml
        qml/controls/ListFrame.qml
        qml/controls/SideList.qml
        qml/controls/PlaybackControls.qml
        qml/controls/ParameterSlider.qml
        qml/controls/FlagLayerEditor.qml
        qml/controls/ToolComboBox.qml
        qml/controls/ToneSpinBox.qml
        qml/controls/ValueSpinBox.qml
        qml/controls/LabeledProgressBar.qml
        qml/controls/DragHud.qml
        qml/controls/SmoothWheelArea.qml
        qml/controls/ShortcutRow.qml
        qml/editors/PitchEditor.qml
        qml/editors/PhonemeEditor.qml
        qml/editors/PitchHorizontalScrollBar.qml
        qml/editors/PhonemeDetailsPanel.qml
        qml/editors/EditorCanvas.js
        qml/editors/EditorCommon.js
        qml/editors/EditorTiming.js
        qml/editors/PitchPainter.js
        qml/editors/PhonemeData.js
        qml/editors/PhonemeGestures.js
        qml/editors/PhonemePainter.js
)

qt_add_library(utautts_style STATIC)
set_target_properties(utautts_style PROPERTIES POSITION_INDEPENDENT_CODE ON)
qt_add_qml_module(utautts_style
    URI UtauTTSStyle
    VERSION 1.0
    IMPORTS QtQuick.Controls.Fusion
    SOURCES
        style/fusionstyle.cpp
        style/fusionstyle.h
        style/styleitem.cpp
        style/styleitem.h
    QML_FILES
        style/Button.qml
        style/CheckBox.qml
        style/ComboBox.qml
        style/Dialog.qml
        style/DialogButtonBox.qml
        style/Frame.qml
        style/ItemDelegate.qml
        style/Menu.qml
        style/MenuBar.qml
        style/MenuBarItem.qml
        style/MenuItem.qml
        style/MenuSeparator.qml
        style/ProgressBar.qml
        style/RadioButton.qml
        style/RoundButton.qml
        style/ScrollBar.qml
        style/ScrollView.qml
        style/Slider.qml
        style/SpinBox.qml
        style/SplitView.qml
        style/Switch.qml
        style/TabBar.qml
        style/TabButton.qml
        style/TextArea.qml
        style/TextField.qml
        style/ToolBar.qml
        style/ToolButton.qml
        style/ToolTip.qml
)
target_include_directories(utautts_style PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}/style")
target_link_libraries(utautts_style PRIVATE Qt6::Quick Qt6::Widgets)
target_link_libraries(utautts PRIVATE utautts_styleplugin Qt6::Widgets)

set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon16.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon16.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon32.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon32.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon64.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon64.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon128.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon128.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon256.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon256.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon512.png"
    PROPERTIES QT_RESOURCE_ALIAS "icon512.png"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../tools/intonation-lab/japanese-v1.json"
    PROPERTIES QT_RESOURCE_ALIAS "japanese-v1.json"
)
qt_add_resources(utautts "intonationLabCorpus"
    PREFIX "/training"
    FILES "${CMAKE_CURRENT_SOURCE_DIR}/../tools/intonation-lab/japanese-v1.json"
)

qt_add_resources(utautts "appicon"
    PREFIX "/icons"
    FILES
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon16.png"
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon32.png"
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon64.png"
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon128.png"
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon256.png"
        "${CMAKE_CURRENT_SOURCE_DIR}/../icons/icon512.png"
)

if(CMAKE_SYSTEM_NAME STREQUAL "Linux")
    # PIEだけでは外部データ参照やCOPY再配置が残るため、Qtの要件に合わせる。
    target_compile_options(utautts PRIVATE -fPIC)
    target_link_options(utautts PRIVATE "LINKER:-z,nocopyreloc" "LINKER:-z,text")
endif()

# QMLとメタオブジェクトの生成コードがWindowsのCOFFセクション上限を超えるため。
if(MINGW)
    target_compile_options(utautts PRIVATE -Wa,-mbig-obj)
endif()

set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../LICENSE"
    PROPERTIES QT_RESOURCE_ALIAS "LICENSE"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES.txt"
    PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES.txt"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../LICENSE-SCOPE.md"
    PROPERTIES QT_RESOURCE_ALIAS "LICENSE-SCOPE.md"
)
set_source_files_properties(
    "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-ANDROID.txt"
    PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES-ANDROID.txt"
)
file(GLOB_RECURSE legal_notice_files CONFIGURE_DEPENDS
    "${CMAKE_CURRENT_SOURCE_DIR}/../licenses/*.txt"
)
foreach(notice_file ${legal_notice_files})
    file(RELATIVE_PATH notice_name "${CMAKE_CURRENT_SOURCE_DIR}/../licenses" "${notice_file}")
    file(TO_CMAKE_PATH "${notice_name}" notice_name)
    set_source_files_properties("${notice_file}" PROPERTIES QT_RESOURCE_ALIAS "licenses/${notice_name}")
endforeach()
set_source_files_properties("${CMAKE_CURRENT_SOURCE_DIR}/../models/README.md" PROPERTIES QT_RESOURCE_ALIAS "models/README.md")
set_source_files_properties("${CMAKE_CURRENT_SOURCE_DIR}/../voice/README.md" PROPERTIES QT_RESOURCE_ALIAS "voice/README.md")
set_source_files_properties("${CMAKE_CURRENT_SOURCE_DIR}/../docs/voicebank.md" PROPERTIES QT_RESOURCE_ALIAS "voicebank.md")
set(legal_files
    "${CMAKE_CURRENT_SOURCE_DIR}/../LICENSE"
    "${CMAKE_CURRENT_SOURCE_DIR}/../LICENSE-SCOPE.md"
    "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES.txt"
    "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-ANDROID.txt"
    "${CMAKE_CURRENT_SOURCE_DIR}/../models/README.md"
    "${CMAKE_CURRENT_SOURCE_DIR}/../voice/README.md"
    "${CMAKE_CURRENT_SOURCE_DIR}/../docs/voicebank.md"
    ${legal_notice_files}
)
if(EMSCRIPTEN)
    set(web_notice "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-WEB.txt")
    set_source_files_properties("${web_notice}" PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES-WEB.txt")
    list(APPEND legal_files "${web_notice}")
    set(web_go_notice "${CMAKE_CURRENT_BINARY_DIR}/Go-Web.txt")
    if(NOT EXISTS "${web_go_notice}")
        message(FATAL_ERROR "Run go run ./cmd/tools/build web-qt to collect Go license notices")
    endif()
    set_source_files_properties("${web_go_notice}" PROPERTIES QT_RESOURCE_ALIAS "licenses/Go/Web.txt")
    list(APPEND legal_files "${web_go_notice}")
    set(dict_notice "${CMAKE_CURRENT_SOURCE_DIR}/../web/dist/openjtalk/dict/COPYING")
    if(EXISTS "${dict_notice}")
        set_source_files_properties("${dict_notice}" PROPERTIES QT_RESOURCE_ALIAS "licenses/openjtalk/DICTIONARY_COPYING.txt")
        list(APPEND legal_files "${dict_notice}")
    endif()
endif()
if(EMSCRIPTEN OR ANDROID)
    foreach(name IN ITEMS LICENSE.txt MACRODEFINITIONS-LICENSE.txt OOURA-NOTICE.txt)
        set(world_notice "${CMAKE_CURRENT_SOURCE_DIR}/../third_party/world/${name}")
        set_source_files_properties("${world_notice}" PROPERTIES QT_RESOURCE_ALIAS "licenses/WORLD/${name}")
        list(APPEND legal_files "${world_notice}")
    endforeach()
endif()
if(WIN32)
    set_source_files_properties(
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-WINDOWS-GUI.txt"
        PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES-WINDOWS-GUI.txt"
    )
    list(APPEND legal_files
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-WINDOWS-GUI.txt"
    )
endif()
if(APPLE)
    set_source_files_properties(
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-MACOS-GUI.txt"
        PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES-MACOS-GUI.txt"
    )
    list(APPEND legal_files
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-MACOS-GUI.txt"
    )
endif()
if(CMAKE_SYSTEM_NAME STREQUAL "Linux")
    set_source_files_properties(
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-LINUX-GUI.txt"
        PROPERTIES QT_RESOURCE_ALIAS "THIRD_PARTY_NOTICES-LINUX-GUI.txt"
    )
    list(APPEND legal_files
        "${CMAKE_CURRENT_SOURCE_DIR}/../THIRD_PARTY_NOTICES-LINUX-GUI.txt"
    )
endif()
qt_add_resources(utautts "legal"
    PREFIX "/legal"
    FILES ${legal_files}
)

file(GLOB lang_files CONFIGURE_DEPENDS
    "${CMAKE_CURRENT_SOURCE_DIR}/lang/*.json"
)
foreach(lang_file ${lang_files})
    get_filename_component(lang_name "${lang_file}" NAME)
    set_source_files_properties("${lang_file}" PROPERTIES QT_RESOURCE_ALIAS "${lang_name}")
endforeach()
qt_add_resources(utautts "lang"
    PREFIX "/lang"
    FILES
        ${lang_files}
)

# C++側のtr()はQMLのJSONとは別に.qmを使う。.tsは手で訳し、.qmはビルド時に作って資源へ入れる。
qt_add_translations(utautts
    SOURCE_TARGETS utautts
    TS_FILES
        i18n/utautts_ja.ts
        i18n/utautts_en.ts
        i18n/utautts_zh.ts
        i18n/utautts_ko.ts
        i18n/utautts_es.ts
        i18n/utautts_pt.ts
    RESOURCE_PREFIX "/i18n"
    LUPDATE_OPTIONS -locations relative
)

# licenses/MATERIAL-SYMBOLS.txtの帰属表示に従うこと。
file(GLOB font_files CONFIGURE_DEPENDS
    "${CMAKE_CURRENT_SOURCE_DIR}/fonts/*.ttf"
)
if(EMSCRIPTEN)
    # Web版は端末のフォントを使えないので、LINE Seed JPに無い文字の分を持たせる。
    # licenses/NOTO-SANS-CJK.txtの帰属表示に従うこと。
    file(GLOB web_font_files CONFIGURE_DEPENDS
        "${CMAKE_CURRENT_SOURCE_DIR}/fonts/web/*.otf"
    )
    list(APPEND font_files ${web_font_files})
endif()
foreach(font_file ${font_files})
    get_filename_component(font_name "${font_file}" NAME)
    set_source_files_properties("${font_file}" PROPERTIES QT_RESOURCE_ALIAS "${font_name}")
endforeach()
qt_add_resources(utautts "fonts"
    PREFIX "/fonts"
    FILES
        ${font_files}
)

if(NOT EMSCRIPTEN)
    if(WIN32)
        target_link_libraries(utautts PRIVATE "${UTAUTTS_NATIVE_DIR}/utautts_native.dll.a")
    elseif(APPLE)
        target_link_libraries(utautts PRIVATE "${UTAUTTS_NATIVE_DIR}/libutautts_native.dylib")
    else()
        target_link_libraries(utautts PRIVATE "${UTAUTTS_NATIVE_DIR}/libutautts_native.so")
    endif()
endif()

target_include_directories(utautts PRIVATE src)
target_compile_definitions(utautts PRIVATE
    UTAUTTS_APP_NAME="${UTAUTTS_APP_NAME}"
    UTAUTTS_VERSION="${UTAUTTS_APP_VERSION}"
    UTAUTTS_UPDATE_SCHEMA="${UTAUTTS_UPDATE_SCHEMA}"
    UTAUTTS_MIGRATION_SCHEMA="${UTAUTTS_MIGRATION_SCHEMA}"
    UTAUTTS_APP_ORGANIZATION="${UTAUTTS_APP_ORGANIZATION}"
    UTAUTTS_APP_REPOSITORY="${UTAUTTS_APP_REPOSITORY}"
)
if(ANDROID)
    target_compile_definitions(utautts PRIVATE
        UTAUTTS_ANDROID_RUNTIME_ID="${UTAUTTS_ANDROID_RUNTIME_ID}"
    )
    if(NOT EXISTS "${UTAUTTS_NATIVE_DIR}/libutautts_native.so")
        message(FATAL_ERROR "Android native libraries were not found in ${UTAUTTS_NATIVE_DIR}; run the Android build script first")
    endif()
    string(REGEX MATCH "^v?([0-9]+)\\.([0-9]+)\\.([0-9]+)" _android_version "${UTAUTTS_APP_VERSION}")
    set(UTAUTTS_ANDROID_VERSION_NAME "${CMAKE_MATCH_1}.${CMAKE_MATCH_2}.${CMAKE_MATCH_3}")
    math(EXPR UTAUTTS_ANDROID_VERSION_CODE "${CMAKE_MATCH_1} * 10000 + ${CMAKE_MATCH_2} * 100 + ${CMAKE_MATCH_3}")
    if(TARGET Qt6::Multimedia)
        get_target_property(_qt_multimedia_plugins Qt6::Multimedia _qt_plugins)
        if(_qt_multimedia_plugins)
            list(FILTER _qt_multimedia_plugins EXCLUDE REGEX "QFFmpegMediaPlugin")
            set_property(TARGET Qt6::Multimedia PROPERTY _qt_plugins "${_qt_multimedia_plugins}")
        endif()
    endif()
    set_target_properties(utautts PROPERTIES
        QT_ANDROID_PACKAGE_SOURCE_DIR "${UTAUTTS_ANDROID_PACKAGE_SOURCE_DIR}"
        QT_ANDROID_EXTRA_LIBS "${UTAUTTS_NATIVE_DIR}/libutautts_native.so;${UTAUTTS_NATIVE_DIR}/libutautts-world-engine.so;${UTAUTTS_NATIVE_DIR}/libutautts-openjtalk-engine.so"
        QT_ANDROID_VERSION_CODE "${UTAUTTS_ANDROID_VERSION_CODE}"
        QT_ANDROID_VERSION_NAME "${UTAUTTS_ANDROID_VERSION_NAME}"
        QT_ANDROID_MIN_SDK_VERSION 26
        QT_ANDROID_TARGET_SDK_VERSION 35
    )
endif()
target_link_libraries(utautts PRIVATE Qt6::Quick Qt6::QuickControls2)
if(EMSCRIPTEN)
    target_link_libraries(utautts PRIVATE Qt6::QuickControls2Fusion)
    target_compile_definitions(utautts PRIVATE UTAUTTS_WASM)
else()
    target_link_libraries(utautts PRIVATE Qt6::Multimedia Qt6::Concurrent)
endif()

option(UTAUTTS_BUILD_QML_TESTS "Build the desktop Qt Quick tests" OFF)
if(UTAUTTS_BUILD_QML_TESTS AND NOT EMSCRIPTEN AND NOT ANDROID)
    enable_testing()
    find_package(Qt6 REQUIRED COMPONENTS QuickTest)
    qt_add_executable(utautts_qmltests
        tests/quicktest.cpp
        src/platform/media.h
        ${utautts_media_sources}
        src/platform/media_register.cpp
        src/platform/platform.h
        src/platform/platform.cpp
    )
    get_target_property(utautts_qml_files utautts QT_QML_MODULE_QML_FILES)
    set(utautts_test_qml_files)
    foreach(qml_file IN LISTS utautts_qml_files)
        file(RELATIVE_PATH qml_relative "${CMAKE_CURRENT_SOURCE_DIR}" "${qml_file}")
        list(APPEND utautts_test_qml_files "${qml_relative}")
    endforeach()
    qt_add_qml_module(utautts_qmltests
        URI UtauTTS
        VERSION 1.0
        OUTPUT_DIRECTORY "${CMAKE_CURRENT_BINARY_DIR}/tests/UtauTTS"
        NO_CACHEGEN
        QML_FILES ${utautts_test_qml_files}
    )
    qt_add_resources(utautts_qmltests "testIconFont"
        PREFIX "/fonts"
        FILES "${CMAKE_CURRENT_SOURCE_DIR}/fonts/MaterialSymbolsOutlined-subset.ttf"
    )
    target_include_directories(utautts_qmltests PRIVATE src)
    target_compile_definitions(utautts_qmltests PRIVATE
        QUICK_TEST_SOURCE_DIR="${CMAKE_CURRENT_SOURCE_DIR}/tests"
    )
    target_link_libraries(utautts_qmltests PRIVATE
        Qt6::QuickTest Qt6::QuickControls2 Qt6::Multimedia Qt6::Widgets
        utautts_styleplugin
    )
    add_test(NAME utautts_qmltests COMMAND utautts_qmltests -platform offscreen)
endif()

install(TARGETS utautts RUNTIME DESTINATION . LIBRARY DESTINATION lib BUNDLE DESTINATION .)
