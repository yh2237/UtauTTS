package api

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/sidecar"
	"github.com/yh2237/UtauTTS/internal/wavfile"
)

func (s *Server) handleSynthesizeBatch(w http.ResponseWriter, r *http.Request) {
	var request struct {
		WriteText    bool   `json:"write_text"`
		WriteLab     bool   `json:"write_lab"`
		TextEncoding string `json:"text_encoding"`
		Items        []struct {
			Name    string           `json:"name"`
			Request SynthesisRequest `json:"request"`
		} `json:"items"`
	}
	if err := decodeJSONBody(w, r, &request); err != nil {
		writeAPIError(w, jsonDecodeStatus(err), err)
		return
	}
	if len(request.Items) == 0 {
		writeAPIError(w, http.StatusBadRequest, invalidInput("items", "1-16 items", "items are required"))
		return
	}
	if len(request.Items) > maxBatchItems {
		writeAPIError(w, http.StatusRequestEntityTooLarge, invalidInput("items", fmt.Sprintf("at most %d items", maxBatchItems), fmt.Sprintf("batch supports at most %d items", maxBatchItems)))
		return
	}
	if request.WriteText {
		if _, err := sidecar.TextBytes("", request.TextEncoding); err != nil {
			writeAPIError(w, http.StatusBadRequest, &inputError{field: "text_encoding", expected: "utf-8 or shift_jis", err: err})
			return
		}
	}
	names := make([]string, len(request.Items))
	seenNames := make(map[string]struct{}, len(request.Items))
	for index, item := range request.Items {
		name := ""
		if strings.TrimSpace(item.Name) != "" {
			var ok bool
			name, ok = batchFileName(item.Name)
			if !ok {
				writeAPIError(w, http.StatusBadRequest, invalidInput(fmt.Sprintf("items[%d].name", index), "a file name usable on every OS", fmt.Sprintf("invalid batch filename %q", item.Name)))
				return
			}
		}
		if name == "" {
			name = fmt.Sprintf("utterance-%d.wav", index+1)
		}
		if !strings.EqualFold(filepath.Ext(name), ".wav") {
			name += ".wav"
		}
		key := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if _, exists := seenNames[key]; exists {
			writeAPIError(w, http.StatusBadRequest, invalidInput(fmt.Sprintf("items[%d].name", index), "a unique file name", fmt.Sprintf("duplicate batch filename %q", name)))
			return
		}
		seenNames[key] = struct{}{}
		names[index] = name
	}
	release, status, err := s.acquire(r.Context(), s.batchSem, &s.batchWaiting)
	if err != nil {
		writeAPIError(w, status, err)
		return
	}
	defer release()
	output, err := os.CreateTemp("", "utautts-batch-*.zip")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	outputPath := output.Name()
	defer func() {
		_ = output.Close()
		_ = os.Remove(outputPath)
	}()
	archive := zip.NewWriter(output)
	totalWAVBytes := 0
	for index, item := range request.Items {
		result, status, err := s.synthesize(r.Context(), item.Request)
		if err != nil {
			writeAPIError(w, status, fmt.Errorf("item %d: %w", index+1, err))
			return
		}
		name := names[index]
		wav := wavfile.Bytes(result.Audio)
		totalWAVBytes += len(wav)
		if totalWAVBytes > maxBatchWAVBytes {
			writeAPIError(w, http.StatusRequestEntityTooLarge, errors.New("batch audio exceeds 256 MiB"))
			return
		}
		if err := addZipFile(archive, name, wav); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		if request.WriteText {
			text := item.Request.Text
			if text == "" {
				text = item.Request.ReadingOrKana()
			}
			data, err := sidecar.TextBytes(text, request.TextEncoding)
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, err)
				return
			}
			if err := addZipFile(archive, base+".txt", data); err != nil {
				writeAPIError(w, http.StatusInternalServerError, err)
				return
			}
		}
		if request.WriteLab {
			data, err := sidecar.LabBytes(result.Lab)
			if err != nil {
				writeAPIError(w, http.StatusUnprocessableEntity, err)
				return
			}
			if err := addZipFile(archive, base+".lab", data); err != nil {
				writeAPIError(w, http.StatusInternalServerError, err)
				return
			}
		}
	}
	if err := archive.Close(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := output.Seek(0, io.SeekStart); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	if err := r.Context().Err(); err != nil {
		writeAPIError(w, http.StatusRequestTimeout, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="utautts-audio.zip"`)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, output); err != nil {
		log.Printf("write batch response: %v", err)
	}
}

func addZipFile(archive *zip.Writer, name string, data []byte) error {
	entry, err := archive.Create(name)
	if err != nil {
		return err
	}
	_, err = entry.Write(data)
	return err
}

// batchFileNameは、ZIPに入れる名前をフォルダを含まない1つのファイル名にする。
// どのOSで展開しても安全でない名前はfalseを返す。
func batchFileName(name string) (string, bool) {
	name = name[strings.LastIndexAny(name, "/\\")+1:]
	if name == "" {
		return "", true
	}
	if name == "." || name == ".." || strings.ContainsAny(name, ":\x00<>\"|?*") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", false
	}
	for _, r := range name {
		if r < 0x20 {
			return "", false
		}
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "", false
	}
	return name, true
}
