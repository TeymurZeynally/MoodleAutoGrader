package extract

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"moodle-autograder/internal/domain/work"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestViewerListsAndOpensNestedArchives(t *testing.T) {
	inner := zipOf(t, map[string]string{"src/App.cs": "class App {}"})
	outer := zipOf(t, map[string]string{"report.txt": "hello", "code/inner.zip": string(inner), "../evil.cs": "x"})
	entries, err := List(context.Background(), "lab.zip", outer, nil, DefaultProfile)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]Entry{}
	for _, e := range entries {
		got[e.Path] = e
	}

	if got["code/inner.zip"].Kind != "archive" || got["report.txt"].Kind != "text" || got["../evil.cs"].Note == "" {
		t.Fatalf("entries: %+v", entries)
	}

	nested, err := List(context.Background(), "lab.zip", outer, []string{"code/inner.zip"}, DefaultProfile)
	if err != nil || len(nested) != 1 || nested[0].Path != "src/App.cs" {
		t.Fatalf("nested: %+v %v", nested, err)
	}

	body, name, err := Open(context.Background(), "lab.zip", outer, []string{"code/inner.zip", "src/App.cs"})
	if err != nil || string(body) != "class App {}" || name != "src/App.cs" {
		t.Fatalf("open: %q %q %v", body, name, err)
	}

	if _, _, err := Open(context.Background(), "lab.zip", outer, []string{"../evil.cs"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unsafe entry must not open: %v", err)
	}
}

// Zip bombs inflate 64 MB of zeros from a few kilobytes. Whether the header tells the truth or lies about the size,
// nothing larger than the view limit is returned and it fails fast.
func TestViewerStopsZipBombs(t *testing.T) {
	var deflated bytes.Buffer
	fw, _ := flate.NewWriter(&deflated, flate.BestCompression)
	_, _ = fw.Write(make([]byte, 64<<20))
	_ = fw.Close()
	for _, declared := range []uint64{64 << 20, 100} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.CreateRaw(&zip.FileHeader{Name: "bomb.cs", Method: zip.Deflate, CompressedSize64: uint64(deflated.Len()), UncompressedSize64: declared}) //nolint:gosec // G115: a length is never negative
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(deflated.Bytes())
		_ = zw.Close()
		start := time.Now()
		body, _, err := Open(context.Background(), "bomb.zip", buf.Bytes(), []string{"bomb.cs"})
		if err == nil || body != nil || time.Since(start) > 5*time.Second {
			t.Fatalf("declared %d: body %d bytes, err %v, %s", declared, len(body), err, time.Since(start))
		}
		if declared > MaxViewBytes && !errors.Is(err, ErrTooLarge) {
			t.Fatalf("honest header: want ErrTooLarge, got %v", err)
		}
	}
}

func TestDetectServesActiveContentAsText(t *testing.T) {
	for name, data := range map[string]string{"x.html": "<script>alert(1)</script>", "x.svg": "<svg onload=alert(1)>", "x.cs": "class A {}"} {
		if _, ctype := Detect(name, []byte(data)); !strings.HasPrefix(ctype, "text/plain") {
			t.Fatalf("%s served as %s", name, ctype)
		}
	}

	if kind, ctype := Detect("a.pdf", []byte("%PDF-1.7")); kind != "pdf" || ctype != "application/pdf" {
		t.Fatal(kind, ctype)
	}
}

func TestOtherTextFilesAreKeptForTheSimilarityCheck(t *testing.T) {
	z := zipOf(t, map[string]string{
		"api/App.cs": "class App {}", "api/appsettings.json": `{"a": 1}`, "Dockerfile": "FROM x", "docker-compose.yml": "services:",
		"web/package-lock.json": "{}", "web/logo.svg": "<svg/>", "bin/Debug/x.json": "{}", "notes.bin": "a\x00b",
	})
	var s work.Snapshot
	Add(context.Background(), &s, "lab.zip", z, DefaultLimits, DefaultProfile, noPDF)
	var text []string
	for _, f := range s.Text {
		text = append(text, f.Path)
	}

	slices.Sort(text)
	if len(s.Code) != 1 || strings.Join(text, ",") != "Dockerfile,api/appsettings.json,docker-compose.yml" {
		t.Fatalf("code %d, text %v", len(s.Code), text)
	}
}

// zipOfRaw is a zip whose names are stored as given, not marked as UTF-8, as Windows writes them.
func zipOfRaw(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, NonUTF8: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// The code page of names Windows did not mark as UTF-8 is guessed from the names of the archive; a guess the detector is
// not sure of reads them as CP866. Whatever the guess, an entry opens by the name the list gave.
func TestNamesInACodePageAreReadAndOpen(t *testing.T) {
	in := func(e encoding.Encoding, names ...string) map[string]string {
		files := map[string]string{}
		for _, n := range names {
			b, err := e.NewEncoder().String(n)
			if err != nil {
				t.Fatal(err)
			}
			files[b] = n
		}

		return files
	}
	utf8Unmarked := map[string]string{"Отчёт.txt": "Отчёт.txt"} // Info-ZIP on Linux
	maps.Copy(utf8Unmarked, in(charmap.CodePage866, "Отчет.docx"))
	for _, c := range []struct {
		files map[string]string // raw name -> the name it should read as, "" when any
	}{
		{in(charmap.CodePage866, "Лабораторная работа 1. Отчет.docx")},
		{utf8Unmarked}, // one short CP866 name: too little to guess, read as CP866
		{in(charmap.Windows1251, "Лабораторная работа 3/Отчет по лабораторной.docx", "Лабораторная работа 3/Скриншоты/результат.png")},
		{in(simplifiedchinese.GBK, "实验报告/第一次作业.docx")},
		{map[string]string{"\x83\x8c\x83|\x81[\x83g.docx": ""}}, // a short Shift JIS name the detector misses
	} {
		data := zipOfRaw(t, c.files)
		entries, err := List(context.Background(), "lab.zip", data, nil, DefaultProfile)
		if err != nil || len(entries) != len(c.files) {
			t.Fatalf("list: %+v %v", entries, err)
		}

		wants := slices.Collect(maps.Values(c.files))
		for _, e := range entries {
			if !utf8.ValidString(e.Path) || !slices.Contains(wants, "") && !slices.Contains(wants, e.Path) {
				t.Fatalf("read as %q, want one of %q", e.Path, wants)
			}
			if _, _, err := Open(context.Background(), "lab.zip", data, []string{e.Path}); err != nil {
				t.Fatalf("%q does not open: %v", e.Path, err)
			}
		}
	}
}
