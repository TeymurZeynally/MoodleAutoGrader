package extract

import (
	"bytes"
	"context"
	"strings"
	"unicode/utf8"

	"github.com/mholt/archives"
	"github.com/wlynxg/chardet"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
)

// A zip made by an archiver that does not mark its names as UTF-8 (the one built into Windows, older 7-Zip and WinRAR)
// stores a name that is not ASCII in the code page of the system it was made on, and nothing in the archive says which.
// The code page is guessed by a charset detector (a port of Mozilla's and Python's chardet) from all such names of the
// archive at once: one short name is too little to go by. A guess it is not sure of falls back to CP866, the DOS code
// page of Russian Windows. The list of an archive and the opening of an entry guess from the same names the same way,
// so an entry is found by the name the list gave even when the guess is wrong.
const (
	minConfidence = 0.8
	maxGuessBytes = 64 << 10 // of names to guess from
)

// namesOf tells how the names of an archive's entries read in UTF-8. A valid UTF-8 name stays as it is, marked or not:
// Info-ZIP on Linux does not mark it. Only zip has other encodings: rar and 7z store Unicode.
func namesOf(ctx context.Context, ex archives.Extractor, data []byte) func(string) string {
	keep := func(name string) string { return name }
	if _, ok := ex.(archives.Zip); !ok {
		return keep
	}

	var raw bytes.Buffer
	_ = ex.Extract(ctx, bytes.NewReader(data), func(_ context.Context, f archives.FileInfo) error { // a broken archive fails the pass that reads it
		if !utf8.ValidString(f.NameInArchive) && raw.Len() < maxGuessBytes {
			raw.WriteString(f.NameInArchive + "\n")
		}
		return nil
	})
	if raw.Len() == 0 {
		return keep
	}

	enc := codePage(chardet.Detect(raw.Bytes()))
	return func(name string) string {
		if utf8.ValidString(name) {
			return name
		}
		if s, err := enc.NewDecoder().String(name); err == nil && utf8.ValidString(s) {
			return s
		}

		return strings.ToValidUTF8(name, "�")
	}
}

// codePage is the encoding the detector named, or CP866 when it is not sure or names one Go does not have.
func codePage(r chardet.Result) encoding.Encoding {
	if r.Confidence < minConfidence {
		return charmap.CodePage866
	}

	if e, err := htmlindex.Get(r.Encoding); err == nil {
		return e
	}

	if e, err := ianaindex.IANA.Encoding(r.Encoding); err == nil && e != nil {
		return e
	}

	return charmap.CodePage866
}
