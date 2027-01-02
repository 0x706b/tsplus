package neoscriptbaseline

import (
	"regexp"
	"strings"
)

var (
	helpHeader            = regexp.MustCompile(`(?m)^[-+ ]?tsc: The TypeScript Compiler - Version [^\n]+$`)
	ansiStyle             = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	libArgumentDiagnostic = regexp.MustCompile(`^(?:error TS6046: |[^\n]+\([0-9]+,[0-9]+\): error TS6046: )Argument for '--lib' option must be: 'es5', 'es6', 'es2015',`)
)

// OutputDiff projects only the output-comparison section, never emitted-source differences.
func (p *Projection) OutputDiff(text string) string {
	const marker = "--- nonIncremental.output.txt\n+++ incremental.output.txt\n"
	before, after, ok := strings.Cut(text, marker)
	if !ok {
		return text
	}
	end := strings.Index(after, "\n--- ")
	if end < 0 {
		end = len(after)
	}
	return before + marker + p.Output(after[:end]) + after[end:]
}

func projectPublicOutput(text string) string {
	isHelp := helpHeader.MatchString(text)
	if isHelp {
		for name, body := range map[string]string{
			"neoscriptEnabled": "Enable neoscript annotations and language features.\ntype: boolean\ndefault: true",
			"neoscriptConfig":  "Specify the neoscript import and trace mapping file.",
			"neoscriptTypes":   "Specify neoscript external annotation files or modules.",
		} {
			text = strings.ReplaceAll(text, "\x1b[94m--"+name+"\x1b[39m\n"+body+"\n\n", "")
		}
	}
	lines := strings.Split(text, "\n")
	inLibraryList := false
	for i, line := range lines {
		plain := ansiStyle.ReplaceAllString(line, "")
		// Unified output diffs prefix help lines with '-' or '+'. Source diffs must
		// not acquire help treatment merely because a string mentions a library list.
		if len(plain) != 0 && (plain[0] == '-' || plain[0] == '+') {
			plain = plain[1:]
		}
		if isHelp && (plain == "Specify a set of bundled library declaration files that describe the target runtime environment." ||
			strings.HasPrefix(strings.TrimLeft(plain, " "), "--lib ") && strings.Contains(plain, "Specify a set of bundled library declaration files")) {
			inLibraryList = true
			continue
		}
		if inLibraryList {
			list := strings.TrimLeft(plain, " ")
			_, libraries, isList := strings.Cut(list, "one or more:")
			if list == "" || isList && strings.HasPrefix(strings.TrimLeft(libraries, " "), "es5,") || strings.HasPrefix(plain, "                         ") {
				if trimmed, ok := strings.CutSuffix(line, ", neoscript"); ok {
					lines[i] = trimmed
				}
				continue
			}
			inLibraryList = false
		}
		if libArgumentDiagnostic.MatchString(plain) {
			lines[i] = strings.Replace(line, ", 'neoscript'.", ".", 1)
		}
	}
	return strings.Join(lines, "\n")
}
