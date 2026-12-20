package main

import (
	"bytes"
	"errors"
	"unicode/utf8"
)

// errNotText is shown to the person as is, so it stays in plain words.
var errNotText = errors.New("这像是一段音频、图片或别的非文字文件，现在还存不了原声，先没有存。 / This looks like audio, an image or another non-text file. Voice recordings cannot be stored yet, so nothing was saved.")

// looksNonText reports whether raw is audio, an image, a video or another
// binary file rather than text. The browser's File.text() has already turned
// invalid bytes into U+FFFD by the time Studio sees them, so NUL bytes, a
// structured magic number and a high U+FFFD share are the signals that survive.
func looksNonText(raw []byte) bool {
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 || mediaMagic(raw) {
		return true
	}
	bad := bytes.Count(raw, []byte(string(utf8.RuneError)))
	return bad >= 8 && bad*20 >= utf8.RuneCount(raw)
}

// A magic number alone is not enough: a note may start with "RIFF" or "ID3".
// Each prefix is checked together with the structure that follows it.
func mediaMagic(raw []byte) bool {
	at := func(off int, s string) bool { return len(raw) >= off+len(s) && string(raw[off:off+len(s)]) == s }
	// Only C0 controls: bytes >= 0x80 also start ordinary Chinese characters.
	// Tab and line breaks are text: a note may put "ID3" or "OggS" alone on its first line.
	ctrl := func(off int) bool {
		return len(raw) > off && raw[off] < 0x20 && raw[off] != '\t' && raw[off] != '\n' && raw[off] != '\r'
	}
	switch {
	case at(0, "RIFF") && (at(8, "WAVE") || at(8, "AVI ") || at(8, "WEBP")):
		return true
	case len(raw) > 0 && raw[0] == 0 && at(4, "ftyp"), at(0, "#!AMR\n"), at(0, "#!AMR-WB\n"), at(0, "#!SILK_V3"), at(1, "#!SILK_V3"):
		return true
	case at(0, "GIF87a"), at(0, "GIF89a"), at(0, "\x89PNG\r\n"):
		return true
	case at(0, "ID3") && ctrl(3), at(0, "OggS") && ctrl(4), at(0, "fLaC") && len(raw) > 4 && (raw[4] == 0 || raw[4] == 0x80):
		return true
	}
	return false
}
