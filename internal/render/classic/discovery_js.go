//go:build js

package classic

func DefaultToolDirectories() []string { return nil }

func DiscoverTools(_ []string) ToolCatalog {
	return ToolCatalog{
		Resamplers: nil,
		Wavtools:   builtInWavtools(),
	}
}
