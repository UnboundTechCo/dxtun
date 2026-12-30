// Command similar compares our Go code with other code by machine and tells
// how much of ours is also there. It prints numbers and places in our files,
// never the other code, so nobody has to open code that must not be copied.
//
//	go run ./tools/similar -max 60 . /path/to/other/code ...
//
// Without other paths it reads them from the file .compare, one per line,
// which is not in git. tools/check.sh runs it when that file is there. Everyday
// Go repeats itself, so short runs mean nothing; a run of -max words or more
// fails and has to be looked at.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// row is what one of our files has in common with the other code.
type row struct {
	path            string
	shared, longest int
	line            int
}

func main() {
	length := flag.Int("words", 25, "length of a passage in words")
	most := flag.Int("max", 60, "longest run of the same words that passes")
	list := flag.String("list", ".compare", "file with the paths to compare with")
	flag.Parse()
	if flag.NArg() == 0 {
		fail(fmt.Errorf("say which of our folders to compare"))
	}
	others := flag.Args()[1:]
	if len(others) == 0 {
		others = readList(*list)
	}
	if len(others) == 0 {
		fail(fmt.Errorf("nothing to compare with: put the paths into %s, one per line", *list))
	}
	there, files, err := passagesOf(others, *length)
	if err != nil {
		fail(err)
	}
	rows, total, err := compare(flag.Arg(0), there, *length)
	if err != nil {
		fail(err)
	}
	os.Exit(report(rows, total, files, *length, *most))
}

// passagesOf is every passage of the Go files below roots, and their number.
func passagesOf(roots []string, length int) (map[uint64]struct{}, int, error) {
	there, files := map[uint64]struct{}{}, 0
	for _, root := range roots {
		err := goFiles(root, func(_ string, content []byte) {
			files++
			passages(words(content), length, func(hash uint64, _ int) { there[hash] = struct{}{} })
		})
		if err != nil {
			return nil, 0, err
		}
	}
	if files == 0 {
		return nil, 0, fmt.Errorf("no Go files to compare with")
	}
	return there, files, nil
}

// compare looks for our passages among those of the other code.
func compare(ours string, there map[uint64]struct{}, length int) (rows []row, total int, err error) {
	err = goFiles(ours, func(path string, content []byte) {
		found := words(content)
		current, run := row{path: path}, 0
		passages(found, length, func(hash uint64, start int) {
			total++
			if _, same := there[hash]; !same {
				run = 0
				return
			}
			current.shared++
			if run++; run+length-1 > current.longest {
				current.longest, current.line = run+length-1, found[start-run+1].line
			}
		})
		if current.shared > 0 {
			rows = append(rows, current)
		}
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].longest > rows[j].longest })
	return rows, total, err
}

// report prints the longest runs and gives the exit code.
func report(rows []row, total, files, length, most int) int {
	shared, code := 0, 0
	for index, r := range rows {
		shared += r.shared
		if r.longest >= most {
			code = 1
		}
		if index < 10 || r.longest >= most {
			fmt.Printf("  longest run %4d words, %4d passages  %s:%d\n", r.longest, r.shared, r.path, r.line)
		}
	}
	percent := 100 * float64(shared) / float64(max(total, 1))
	fmt.Printf("%d of %d passages of %d words are also in the %d files compared with (%.2f%%)\n", shared, total, length, files, percent)
	if code != 0 {
		fmt.Printf("runs of %d words or more have to be looked at and written another way\n", most)
	}
	return code
}

// readList reads paths, one per line; a pattern stands for all it matches.
func readList(path string) (paths []string) {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	for lines := bufio.NewScanner(file); lines.Scan(); {
		line := os.ExpandEnv(strings.TrimSpace(lines.Text()))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		matches, _ := filepath.Glob(line)
		paths = append(paths, matches...)
	}
	return paths
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "similar:", err)
	os.Exit(2)
}
