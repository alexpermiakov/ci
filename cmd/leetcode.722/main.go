package main

import (
	"fmt"
	"strings"
)

func removeComments(source []string) []string {
	res := []string{}
	sb := strings.Builder{}
	inBlock := false

	for _, line := range source {
		for i := 0; i < len(line); i++ {
			if inBlock {
				if strings.HasPrefix(line[i:], "*/") {
					inBlock = false
					i++
				}
				continue
			}

			if strings.HasPrefix(line[i:], "/*") {
				inBlock = true
				i++
				continue
			}

			if strings.HasPrefix(line[i:], "//") {
				break
			}

			sb.WriteByte(line[i])
		}

		if !inBlock && sb.Len() > 0 {
			res = append(res, sb.String())
			sb.Reset()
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
