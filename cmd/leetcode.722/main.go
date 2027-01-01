package main

import (
	"fmt"
	"strings"
)

func removeComments(source []string) []string {
	res := []string{}
	newLine := strings.Builder{}
	blockStarts := false

	for _, line := range source {
		for i := 0; i < len(line); i++ {
			hasNext := i+1 < len(line)

			if blockStarts {
				if hasNext && line[i] == '*' && line[i+1] == '/' {
					blockStarts = false
					i++
				}
				continue
			}

			if hasNext && line[i] == '/' && line[i+1] == '*' {
				blockStarts = true
				i++
				continue
			}

			if hasNext && line[i] == '/' && line[i+1] == '/' {
				break
			}

			newLine.WriteByte(line[i])
		}

		if !blockStarts && newLine.Len() > 0 {
			res = append(res, newLine.String())
			newLine.Reset()
		}
	}

	return res
}

func main() {
	source := []string{
		"/*Test program */",
		"int main()",
		"{ ",
		"  // variable declaration ",
		"int a, b, c;",
		"/* This is a test",
		"   multiline  ",
		"   comment for ",
		"   testing */",
		"a = b + c;",
		"}"}
	dest := removeComments(source)
	for _, line := range dest {
		fmt.Println(line)
	}

}
