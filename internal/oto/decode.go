package oto

import (
	"strings"

	"github.com/yh2237/utauio/textdecode"
)

func Decode(data []byte) (string, string, error) {
	text, encoding, err := textdecode.Decode(data)
	if err != nil {
		return "", "", err
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text, encoding, nil
}
