package refspeech

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/yh2237/UtauIDX/encoder"
)

func envPath(path string, keys ...string) string {
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return path
}

func encoderEnabled(id string) bool {
	filter, ok := os.LookupEnv("UTAUTTS_ENCODERS")
	if !ok {
		return true
	}
	for _, value := range strings.Split(filter, ",") {
		if strings.TrimSpace(value) == id {
			return true
		}
	}
	return false
}

func loadEncoders(models Models) (_ *encoder.Registry, err error) {
	reg := encoder.NewRegistry()
	loaded := false
	defer func() {
		if !loaded {
			err = errors.Join(err, reg.Close())
		}
	}()
	for _, model := range []struct {
		id       string
		path     string
		optional bool
		load     func(string) (encoder.Encoder, error)
	}{
		{encoder.IDWavLMBasePlusL6, envPath(models.WavLM, "UTAUTTS_WAVLM_PATH", "UTAUTTS_HUBERT_PATH"), false, func(path string) (encoder.Encoder, error) {
			return encoder.LoadWav2Vec2(path, encoder.Wav2Vec2Options{ID: encoder.IDWavLMBasePlusL6, Layer: 6})
		}},
		{encoder.IDWav2Vec2EspeakL20, envPath(models.Espeak, "UTAUTTS_ESPEAK_PATH"), true, func(path string) (encoder.Encoder, error) {
			return encoder.LoadWav2Vec2(path, encoder.Wav2Vec2Options{
				ID: encoder.IDWav2Vec2EspeakL20, Layer: 20,
				ConfigPath:       envPath(models.EspeakConfig, "UTAUTTS_ESPEAK_CONFIG"),
				PreprocessorPath: envPath(models.EspeakPreprocessor, "UTAUTTS_ESPEAK_PREPROCESSOR"),
			})
		}},
		{encoder.IDWhisperSmallL12PosInv, envPath(models.Whisper, "UTAUTTS_WHISPER_PATH"), true, func(path string) (encoder.Encoder, error) {
			return encoder.LoadWhisperEncoder(path, encoder.WhisperOptions{
				ID: encoder.IDWhisperSmallL12PosInv, Layer: 12, ConfigPath: envPath(models.WhisperConfig, "UTAUTTS_WHISPER_CONFIG"),
			})
		}},
	} {
		if !encoderEnabled(model.id) {
			continue
		}
		if model.optional {
			info, err := os.Stat(model.path)
			if model.path == "" || os.IsNotExist(err) || (err == nil && !info.Mode().IsRegular()) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		enc, err := model.load(model.path)
		if err != nil {
			return nil, fmt.Errorf("load reference encoder %s: %w", model.id, err)
		}
		reg.Register(enc)
	}
	if len(reg.IDs()) == 0 {
		return nil, errors.New("no reference encoders enabled")
	}
	loaded = true
	return reg, nil
}
