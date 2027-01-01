package main

import (
	"regexp"
	"strings"
)

const (
	bundledVoicebankSHA256 = "b96d1b21145f22e573afd9ec8aeaad0ec9cbaee581c2623c64addeb31de46b3d"

	openJTalkDictName   = "open_jtalk_dic_utf_8-1.11"
	openJTalkDictURL    = "https://github.com/r9y9/open_jtalk/releases/download/v1.11.1/open_jtalk_dic_utf_8-1.11.tar.gz"
	openJTalkDictSHA256 = "fe6ba0e43542cef98339abdffd903e062008ea170b04e7e2a35da805902f382a"
)

var (
	qtUnusedControlStyles = []string{"FluentWinUI3", "Imagine", "Material", "Universal", "Windows"}
	qtUnusedDialogStyles  = []string{"+Imagine", "+Material", "+Universal"}
	qtUnusedWinStyleDLLs  = []string{
		"Qt6QuickEffects.dll",
		"Qt6QuickControls2FluentWinUI3StyleImpl.dll",
		"Qt6QuickControls2Imagine.dll",
		"Qt6QuickControls2ImagineStyleImpl.dll",
		"Qt6QuickControls2Material.dll",
		"Qt6QuickControls2MaterialStyleImpl.dll",
		"Qt6QuickControls2Universal.dll",
		"Qt6QuickControls2UniversalStyleImpl.dll",
		"Qt6QuickControls2WindowsStyleImpl.dll",
	}
	qtUnusedMacBundlePaths = []string{
		"Frameworks/QtSvg.framework",
		"Frameworks/QtSvgWidgets.framework",
		"Frameworks/QtQmlLocalStorage.framework",
		"Frameworks/QtSql.framework",
		"PlugIns/quick/libqmllocalstorageplugin.dylib",
		"PlugIns/sqldrivers",
		"Resources/qml/QtQuick/LocalStorage",
	}

	qtFFmpegPattern = regexp.MustCompile(`(?i)^(lib)?(ffmpeg|avcodec|avformat|avutil|swresample|swscale).*|ffmpegmediaplugin`)
	qtSVGPattern    = regexp.MustCompile(`(?i)^(lib)?(Qt6?Svg(Widgets)?|qsvg(icon)?)\.(dll|dylib|so(\.\d+)*)$|^(Qt6?Svg(Widgets)?)$`)
)

func isPrunedQtFile(name string) bool {
	if qtFFmpegPattern.MatchString(name) || qtSVGPattern.MatchString(name) {
		return true
	}
	lower := strings.ToLower(name)
	for _, token := range []string{"fluentwinui3", "imagine", "material", "universal", "windowsstyleimpl"} {
		if strings.Contains(lower, token) && (strings.HasSuffix(lower, ".dll") || strings.HasSuffix(lower, ".dylib") || strings.HasSuffix(lower, ".so") || strings.Contains(lower, ".so.")) {
			return true
		}
	}
	return false
}
