package wavfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/yh2237/audiodsp/wav"

	"github.com/yh2237/UtauTTS/internal/atomicfile"
)

type Header struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	Frames        int
}

func ReadHeader(path string) (Header, error) {
	file, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return Header{}, err
	}
	fileSize := info.Size()
	if fileSize < 44 {
		return Header{}, errors.New("wav file too short")
	}

	var riff [12]byte
	if _, err := io.ReadFull(file, riff[:]); err != nil {
		return Header{}, err
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return Header{}, errors.New("not a RIFF/WAVE file")
	}

	var (
		hasFmt        bool
		hasData       bool
		audioFormat   uint16
		channels      uint16
		sampleRate    uint32
		blockAlign    uint16
		bitsPerSample uint16
		dataSize      uint64
	)

	var chunkHeader [8]byte
	for {
		if _, err := io.ReadFull(file, chunkHeader[:]); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return Header{}, err
		}
		chunkID := string(chunkHeader[0:4])
		chunkSize := uint64(binary.LittleEndian.Uint32(chunkHeader[4:8]))
		offset, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return Header{}, err
		}
		if offset < 0 || uint64(offset)+chunkSize > uint64(fileSize) {
			return Header{}, fmt.Errorf("wav chunk %q exceeds file size", chunkID)
		}

		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return Header{}, errors.New("wav fmt chunk too short")
			}
			var fmtBuf [16]byte
			if _, err := io.ReadFull(file, fmtBuf[:]); err != nil {
				return Header{}, err
			}
			audioFormat = binary.LittleEndian.Uint16(fmtBuf[0:2])
			channels = binary.LittleEndian.Uint16(fmtBuf[2:4])
			sampleRate = binary.LittleEndian.Uint32(fmtBuf[4:8])
			blockAlign = binary.LittleEndian.Uint16(fmtBuf[12:14])
			bitsPerSample = binary.LittleEndian.Uint16(fmtBuf[14:16])
			hasFmt = true
			if remaining := chunkSize - 16; remaining > 0 {
				if _, err := file.Seek(int64(remaining), io.SeekCurrent); err != nil {
					return Header{}, err
				}
			}
		case "data":
			dataSize = chunkSize
			hasData = true
			if _, err := file.Seek(int64(chunkSize), io.SeekCurrent); err != nil {
				return Header{}, err
			}
		default:
			if _, err := file.Seek(int64(chunkSize), io.SeekCurrent); err != nil {
				return Header{}, err
			}
		}

		if chunkSize%2 == 1 {
			if _, err := file.Seek(1, io.SeekCurrent); err != nil {
				if !errors.Is(err, io.EOF) {
					return Header{}, err
				}
			}
		}
		if hasFmt && hasData {
			break
		}
	}

	if !hasFmt || !hasData {
		return Header{}, errors.New("missing wav fmt or data chunk")
	}
	if audioFormat != 1 && audioFormat != 3 && audioFormat != 0xFFFE {
		return Header{}, fmt.Errorf("unsupported wav format %d", audioFormat)
	}
	if channels == 0 || sampleRate == 0 || bitsPerSample == 0 {
		return Header{}, errors.New("invalid wav metadata")
	}
	bytesPerFrame := uint64(blockAlign)
	if bytesPerFrame == 0 {
		bytesPerFrame = uint64(channels) * uint64(bitsPerSample) / 8
	}
	if bytesPerFrame == 0 {
		return Header{}, errors.New("invalid wav frame size")
	}
	return Header{
		SampleRate:    int(sampleRate),
		Channels:      int(channels),
		BitsPerSample: int(bitsPerSample),
		Frames:        int(dataSize / bytesPerFrame),
	}, nil
}

func Write(path string, pcm *wav.PCM) error {
	if err := validate(pcm); err != nil {
		return err
	}
	if len(pcm.Data) == 0 {
		return errors.New("empty pcm data")
	}
	return atomicfile.Write(path, func(w io.Writer) error {
		return wav.Encode(w, pcm)
	})
}

func Bytes(pcm *wav.PCM) []byte {
	if err := validate(pcm); err != nil || len(pcm.Data) == 0 {
		return nil
	}
	data, err := wav.Bytes(pcm)
	if err != nil {
		return nil
	}
	return data
}

func validate(pcm *wav.PCM) error {
	if pcm == nil {
		return errors.New("nil pcm")
	}
	if pcm.SampleRate <= 0 || pcm.Channels <= 0 {
		return errors.New("invalid pcm metadata")
	}
	if len(pcm.Data)%pcm.Channels != 0 {
		return errors.New("pcm data is not aligned to channels")
	}
	return nil
}
