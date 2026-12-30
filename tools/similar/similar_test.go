package main

import (
	"os"
	"path/filepath"
	"testing"
)

const other = `package other

import (
	"fmt"
	"os"
)

// Sum adds the numbers.
func Sum(numbers []int) (total int) {
	for _, number := range numbers {
		total += number
	}
	fmt.Println(total)
	os.Exit(total)
	return total
}
`

const copied = `package ours

import "os"

/* Our own words. */
func Sum(numbers []int) (total int) {
	for _, number := range numbers { // another comment
		total += number
	}
	fmt.Println(total)
	os.Exit(total)
	return total
}
`

const own = `package ours

func Longest(words []string) string {
	best := ""
	for _, candidate := range words {
		if len(candidate) > len(best) {
			best = candidate
		}
	}
	return best
}
`

func write(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCompareFindsACopyButNotOwnCode(t *testing.T) {
	const length = 10
	there, files, err := passagesOf([]string{write(t, "other.go", other)}, length)
	if err != nil || files != 1 {
		t.Fatalf("files = %d, err = %v", files, err)
	}
	rows, _, err := compare(write(t, "ours.go", copied), there, length)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %v, err = %v", rows, err)
	}
	if rows[0].longest < 35 || rows[0].line != 6 {
		t.Errorf("longest run %d words at line %d, want the whole function at line 6", rows[0].longest, rows[0].line)
	}
	rows, _, err = compare(write(t, "ours.go", own), there, length)
	if err != nil || len(rows) != 0 {
		t.Errorf("our own code counted as copied: %v, err = %v", rows, err)
	}
}
