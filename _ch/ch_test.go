package main

import (
	"os"
	fp "path/filepath"
	"slices"
	str "strings"
	"testing"
)

func TestHighlightKeywords(t *testing.T) {
	tests := []struct {
		name          string
		in            string
		query         []string
		caseSensitive bool
		want          string
	}{
		{"no query", "abc", nil, false, "abc"},
		{"empty keyword", "abc", []string{""}, false, "abc"},
		{"all occurrences", "go a go", []string{"go"}, false,
			"<go> a <go>"},
		{"ignore case", "Go gO", []string{"go"}, false, "<Go> <gO>"},
		{"case sensitive", "Go go", []string{"go"}, true, "Go <go>"},
		{"overlapping", "abcd", []string{"abc", "bcd"}, false,
			"<abcd>"},
		{"nested", "abcd e", []string{"abcd", "b"}, false,
			"<abcd> e"},
		{"lowercase has different length", "İİ go",
			[]string{"go"}, false, "İİ <go>"},
	}

	colors := str.NewReplacer("<", "\033[1;31m", ">", "\033[0m")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := argsT{
				query:         tt.query,
				caseSensitive: tt.caseSensitive,
			}
			got := highlightKeywords(tt.in, args)
			want := colors.Replace(tt.want)
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestParseFile(t *testing.T) {
	text := "= sheet\n\n== title\n\n" +
		".one\n----\naaa\n\n== x\n----\n\n" +
		".+two -> 2+\n[source,bash]\n----\nbbb\n----\n"
	file := fp.Join(t.TempDir(), "sheet.adoc")
	err := os.WriteFile(file, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		query    []string
		queryNeg []string
		want     []string
	}{
		{"no query", nil, nil, []string{"# one\n", "# two -> 2\n"}},
		{"section match", []string{"title"}, nil,
			[]string{"# one\n", "# two -> 2\n"}},
		{"keyword", []string{"bbb"}, nil, []string{"# two -> 2\n"}},
		{"blank line in block", []string{"== x"}, nil,
			[]string{"# one\n"}},
		{"only negative", nil, []string{"aaa"}, []string{"# two -> 2\n"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := argsT{
				rootDir:  fp.Dir(file),
				query:    tt.query,
				queryNeg: tt.queryNeg,
			}
			var got []string
			for _, item := range parseFile(args, file) {
				got = append(got, item.desc)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilterFiles(t *testing.T) {
	files := []string{"/go/time.adoc", "/go/data.adoc",
		"/go/runtime.adoc"}
	tests := []struct {
		name  string
		names []string
		want  []string
	}{
		{"substring", []string{"time"},
			[]string{"/go/time.adoc", "/go/runtime.adoc"}},
		{"no duplicates", []string{"data", "dat"},
			[]string{"/go/data.adoc"}},
		{"dir name is not matched", []string{"go"}, nil},
		{"extension is not matched", []string{"adoc"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterFiles(files, tt.names)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseOptions(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name          string
		osArgs        []string
		want          int
		rootDir       string
		caseSensitive bool
	}{
		{"no args", []string{"ch"}, 1, "", false},
		{"only query", []string{"ch", "a"}, 1, "", false},
		{"options and query", []string{"ch", "-s", "-d", dir, "a"},
			4, dir, true},
		{"dir after query", []string{"ch", ".go", "-d", dir},
			1, "", false},
		{"option after query", []string{"ch", "a", "-s"},
			1, "", false},
		{"invalid dir", []string{"ch", "-s", "-d", dir + "/none"},
			2, "", true},
		{"missing dir", []string{"ch", "-d"}, 1, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var args argsT
			got := parseOptions(&args, tt.osArgs)
			if got != tt.want {
				t.Errorf("got index %d, want %d", got, tt.want)
			}
			if args.rootDir != tt.rootDir {
				t.Errorf("got dir %q, want %q",
					args.rootDir, tt.rootDir)
			}
			if args.caseSensitive != tt.caseSensitive {
				t.Errorf("got caseSensitive %v, want %v",
					args.caseSensitive, tt.caseSensitive)
			}
		})
	}
}

func TestGetLineType(t *testing.T) {
	tests := []struct {
		line    string
		inBlock bool
		want    int
	}{
		{"", false, lineBlank},
		{"= sheet", false, lineTitle},
		{"== misc", false, lineSection},
		{".list files", false, lineDesc},
		{"----", false, lineDelimiter},
		{"----", true, lineDelimiter},
		{"[source,bash]", false, lineMeta},
		{"// comment", false, lineMeta},
		{"plain text", false, lineUnknown},
		{"...", false, lineUnknown},
		{"", true, lineInfo},
		{"== misc", true, lineInfo},
		{".bashrc", true, lineInfo},
		{"---", true, lineInfo},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got := getLineType(tt.line, tt.inBlock)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
