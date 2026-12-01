package awsconfig

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// BOM is the UTF-8 byte order mark some editors put at the start of a file.
var BOM = []byte("\xef\xbb\xbf")

// CLIProblems returns what makes the AWS CLI (Python's strict configparser)
// reject the whole config file with "Unable to parse config file", although
// hodor reads it fine: a byte order mark, bytes that are not UTF-8, a line
// before the first section, a malformed section header, a line that is not
// `key = value`, a section defined twice, or a key set twice in one section.
// Each problem names its line number. kubectl and k9s call the AWS CLI for
// EKS tokens, so any of these breaks them too.
func CLIProblems(data []byte) []string {
	var problems []string
	if bytes.HasPrefix(data, BOM) {
		problems = append(problems, "line 1: the file starts with an invisible byte order mark (BOM); save it as UTF-8 without BOM")
		data = data[len(BOM):]
	}
	sections := map[string]int{} // header -> first line
	var keys map[string]int
	inSection := false
	section := ""
	for i, line := range strings.Split(string(data), "\n") {
		n := i + 1
		line = strings.TrimRight(line, "\r")
		if !utf8.ValidString(line) {
			problems = append(problems, fmt.Sprintf("line %d: contains characters that are not UTF-8", n))
			continue
		}
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";"):
			continue
		case strings.HasPrefix(trimmed, "["):
			if !strings.HasSuffix(trimmed, "]") || len(trimmed) < 3 {
				problems = append(problems, fmt.Sprintf("line %d: malformed section header %q", n, trimmed))
				inSection, keys = true, nil
				continue
			}
			inSection = true
			section = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			keys = map[string]int{}
			if first, ok := sections[section]; ok {
				problems = append(problems, fmt.Sprintf("line %d: [%s] is already defined on line %d", n, section, first))
				keys = nil // keys of the duplicate are not checked again
				continue
			}
			sections[section] = n
		case !inSection:
			problems = append(problems, fmt.Sprintf("line %d: %q comes before the first [section]", n, trimmed))
		case line[0] == ' ' || line[0] == '\t':
			// Indented line: a continuation of the previous value.
			continue
		case !strings.ContainsAny(trimmed, "=:"):
			problems = append(problems, fmt.Sprintf("line %d: %q is not a key = value line", n, trimmed))
		case keys != nil:
			k := trimmed[:strings.IndexAny(trimmed, "=:")]
			k = strings.ToLower(strings.TrimSpace(k))
			if first, ok := keys[k]; ok {
				problems = append(problems, fmt.Sprintf("line %d: %s is set twice in [%s] (first on line %d)", n, k, section, first))
				continue
			}
			keys[k] = n
		}
	}
	return problems
}
