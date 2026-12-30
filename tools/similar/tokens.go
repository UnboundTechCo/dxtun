package main

import (
	"go/scanner"
	"go/token"
	"hash/maphash"
	"os"
	"path/filepath"
	"strings"
)

// word is one token of a Go file and the line it is on.
type word struct {
	text string
	line int
}

// words are the tokens of a Go source without comments and imports: both say
// nothing about whether code was copied, as imports are the same wherever a
// library is used.
func words(content []byte) []word {
	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(content))
	var scan scanner.Scanner
	scan.Init(file, content, func(token.Position, string) {}, 0)
	var found []word
	importing, depth := false, 0
	for {
		position, kind, literal := scan.Scan()
		switch {
		case kind == token.EOF:
			return found
		case kind == token.IMPORT:
			importing, depth = true, 0
			continue
		case importing:
			if kind == token.LPAREN {
				depth++
			}
			if kind == token.RPAREN {
				depth--
			}
			importing = kind != token.SEMICOLON || depth > 0
			continue
		case kind == token.SEMICOLON:
			continue
		}
		text := literal
		if text == "" {
			text = kind.String()
		}
		found = append(found, word{text, file.Line(position)})
	}
}

var seed = maphash.MakeSeed()

// passages calls each for every run of length words in found, with its hash
// and where it starts.
func passages(found []word, length int, each func(hash uint64, start int)) {
	for start := 0; start+length <= len(found); start++ {
		var hash maphash.Hash
		hash.SetSeed(seed)
		for _, w := range found[start : start+length] {
			hash.WriteString(w.text)
			hash.WriteByte(0)
		}
		each(hash.Sum64(), start)
	}
}

// goFiles calls each with every Go file below root that a person wrote.
func goFiles(root string, each func(path string, content []byte)) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != root && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		generated := strings.HasSuffix(path, ".pb.go") || strings.HasSuffix(path, "_string.go")
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || generated {
			return nil
		}
		content, err := os.ReadFile(path)
		if err == nil {
			each(path, content)
		}
		return err
	})
}
