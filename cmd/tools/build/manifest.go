package main

import (
	"regexp"
	"strings"
)

type pinnedAsset struct {
	Name   string
	URL    string
	SHA256 string
}

const (
	bundledVoicebankSHA256 = "b96d1b21145f22e573afd9ec8aeaad0ec9cbaee581c2623c64addeb31de46b3d"

	openJTalkDictName   = "open_jtalk_dic_utf_8-1.11"
	openJTalkDictURL    = "https://github.com/r9y9/open_jtalk/releases/download/v1.11.1/open_jtalk_dic_utf_8-1.11.tar.gz"
	openJTalkDictSHA256 = "fe6ba0e43542cef98339abdffd903e062008ea170b04e7e2a35da805902f382a"

	unig2pModelName = "unig2p-v0.1.0"
	unig2pModelBase = "https://github.com/yh2237/unig2p-go/releases/download/v0.1.0"

	ortVersion = "1.23.2"
	ortURL     = "https://registry.npmjs.org/onnxruntime-web/-/onnxruntime-web-1.23.2.tgz"
	ortSHA256  = "0b8707d7efab9a2bea63564d66cad79e897cfd0bd627e5ae000488ffc1c45c7d"

	kokoroBase   = "https://huggingface.co/hexgrad/Kokoro-82M/resolve/f3ff3571791e39611d31c381e3a41a3af07b4987"
	kokoroZhBase = "https://huggingface.co/hexgrad/Kokoro-82M-v1.1-zh/resolve/01e7505bd6a7a2ac4975463114c3a7650a9f7218"
	wavlmBase    = "https://huggingface.co/microsoft/wavlm-base-plus/resolve/4c66d4806a428f2e922ccfa1a962776e232d487b"
)

var ortExtractFiles = []string{
	"package/dist/ort.wasm.min.js",
	"package/dist/ort-wasm-simd-threaded.mjs",
	"package/dist/ort-wasm-simd-threaded.wasm",
	"package/dist/ort.webgpu.min.js",
	"package/dist/ort-wasm-simd-threaded.asyncify.mjs",
	"package/dist/ort-wasm-simd-threaded.asyncify.wasm",
}

var unig2pModelAssets = []pinnedAsset{
	{Name: "model.json", URL: unig2pModelBase + "/model.json", SHA256: "ecc594c025daf69771e3fa766602f679955d71845f2f3b30b2c6969b8bf58f68"},
	{Name: "model.safetensors", URL: unig2pModelBase + "/model.safetensors", SHA256: "69954ca5f4520c21cfdf3270fb79a9ab10718a1f02dc60a795a0f8edc039c772"},
}

var referenceModelAssets = []pinnedAsset{
	{Name: "kokoro-v1_0.pth", URL: kokoroBase + "/kokoro-v1_0.pth", SHA256: "496dba118d1a58f5f3db2efc88dbdc216e0483fc89fe6e47ee1f2c53f18ad1e4"},
	{Name: "config.json", URL: kokoroBase + "/config.json", SHA256: "5abb01e2403b072bf03d04fde160443e209d7a0dad49a423be15196b9b43c17f"},
	{Name: "af_heart.pt", URL: kokoroBase + "/voices/af_heart.pt", SHA256: "0ab5709b8ffab19bfd849cd11d98f75b60af7733253ad0d67b12382a102cb4ff"},
	{Name: "ef_dora.pt", URL: kokoroBase + "/voices/ef_dora.pt", SHA256: "d9d69b0f8a2b87a345f269d89639f89dfbd1a6c9da0c498ae36dd34afcf35530"},
	{Name: "pf_dora.pt", URL: kokoroBase + "/voices/pf_dora.pt", SHA256: "07e4ff987c5d5a8c3995efd15cc4f0db7c4c15e881b198d8ab7f67ecf51f5eb7"},
	{Name: "kokoro-zh/kokoro-v1_1-zh.pth", URL: kokoroZhBase + "/kokoro-v1_1-zh.pth", SHA256: "b1d8410fa44dfb5c15471fd6c4225ea6b4e9ac7fa03c98e8bea47a9928476e2b"},
	{Name: "kokoro-zh/config.json", URL: kokoroZhBase + "/config.json", SHA256: "bc333efa5ce4ceff433c8c8e5d027a1eca0166001e4e4a62bea2d26ff7a46890"},
	{Name: "kokoro-zh/zf_001.pt", URL: kokoroZhBase + "/voices/zf_001.pt", SHA256: "9bdc9a87e13e9bb1ea3e7803259c2ecbfebaeeb2ff80b5d0c76df1a464c1c962"},
}

var (
	wavlmConfigAsset = pinnedAsset{
		Name:   "wavlm/config.json",
		URL:    wavlmBase + "/config.json",
		SHA256: "fea6df1c2700a3954fc07e70588aecc9055eeb28db2ff57151a2db0d19180ed4",
	}
	wavlmWeightsAsset = pinnedAsset{
		Name:   "wavlm/pytorch_model.bin",
		URL:    wavlmBase + "/pytorch_model.bin",
		SHA256: "3bb273a6ace99408b50cfc81afdbb7ef2de02da2eab0234e18db608ce692fe51",
	}
)

var referencePackageFiles = []string{
	"kokoro-v1_0.pth",
	"config.json",
	"af_heart.pt",
	"ef_dora.pt",
	"pf_dora.pt",
	"notices.json",
	"wavlm/wavlm-base-plus.safetensors",
	"wavlm/config.json",
	"kokoro-zh/kokoro-v1_1-zh.pth",
	"kokoro-zh/config.json",
	"kokoro-zh/zf_001.pt",
}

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
