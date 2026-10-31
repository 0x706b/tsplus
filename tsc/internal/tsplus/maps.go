package tsplus

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
)

// Mapping supports ordered, global replacements over single-line paths. Patterns
// use the consuming ASCII subset shared by JavaScript RegExp and RE2.
type Mapping struct {
	pattern     *regexp.Regexp
	replacement string
}

func CompileMapping(pattern, replacement string) (Mapping, error) {
	for _, r := range pattern {
		if r > 127 || r == '\n' || r == '\r' {
			return Mapping{}, fmt.Errorf("patterns must be single-line ASCII")
		}
	}
	if strings.Contains(pattern, "[:") {
		return Mapping{}, fmt.Errorf("POSIX character classes are unsupported")
	}
	// Reject constructs with different meanings in JavaScript and RE2, including
	// inline flags, lookarounds, named groups, octal escapes and backreferences.
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			if i == len(pattern) {
				break
			}
			if !strings.ContainsRune(`dDwWbBfnrtv\\.^$|?*+()[]{}/-`, rune(pattern[i])) {
				return Mapping{}, fmt.Errorf("unsupported pattern escape")
			}
		} else if pattern[i] == '(' && i+1 < len(pattern) && pattern[i+1] == '?' && !strings.HasPrefix(pattern[i:], "(?:") {
			return Mapping{}, fmt.Errorf("unsupported group syntax")
		}
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return Mapping{}, err
	}
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return Mapping{}, err
	}
	var hasCapture func(*syntax.Regexp) bool
	hasCapture = func(r *syntax.Regexp) bool {
		if r.Op == syntax.OpCapture {
			return true
		}
		for _, sub := range r.Sub {
			if hasCapture(sub) {
				return true
			}
		}
		return false
	}
	var repeatedCapture func(*syntax.Regexp) bool
	repeatedCapture = func(r *syntax.Regexp) bool {
		if (r.Op == syntax.OpStar || r.Op == syntax.OpPlus || r.Op == syntax.OpRepeat && (r.Max < 0 || r.Max > 1)) && hasCapture(r.Sub[0]) {
			return true
		}
		for _, sub := range r.Sub {
			if repeatedCapture(sub) {
				return true
			}
		}
		return false
	}
	if repeatedCapture(parsed) {
		return Mapping{}, fmt.Errorf("captures inside repeated groups are unsupported")
	}
	var consumes func(*syntax.Regexp) bool
	consumes = func(r *syntax.Regexp) bool {
		switch r.Op {
		case syntax.OpLiteral:
			return len(r.Rune) > 0
		case syntax.OpCharClass, syntax.OpAnyCharNotNL, syntax.OpAnyChar:
			return true
		case syntax.OpCapture, syntax.OpPlus:
			return consumes(r.Sub[0])
		case syntax.OpRepeat:
			return r.Min > 0 && consumes(r.Sub[0])
		case syntax.OpConcat:
			for _, sub := range r.Sub {
				if consumes(sub) {
					return true
				}
			}
		case syntax.OpAlternate:
			for _, sub := range r.Sub {
				if !consumes(sub) {
					return false
				}
			}
			return true
		}
		return false
	}
	if !consumes(parsed) {
		return Mapping{}, fmt.Errorf("patterns that can match empty text are unsupported")
	}
	return Mapping{re, replacement}, nil
}

func (m Mapping) Apply(path string) (string, bool) {
	// Restrict paths as well as patterns: JavaScript uses UTF-16 matching and
	// recognizes additional line terminators that RE2 does not.
	for _, r := range path {
		if r > 127 || r == '\r' || r == '\n' {
			return path, false
		}
	}
	matches := m.pattern.FindAllStringSubmatchIndex(path, -1)
	if len(matches) == 0 {
		return path, false
	}
	var out strings.Builder
	end := 0
	for _, match := range matches {
		out.WriteString(path[end:match[0]])
		replacement := m.replacement
		for i := 0; i < len(replacement); i++ {
			if replacement[i] != '$' || i+1 == len(replacement) {
				out.WriteByte(replacement[i])
				continue
			}
			c := replacement[i+1]
			switch c {
			case '$':
				out.WriteByte('$')
				i++
			case '&':
				out.WriteString(path[match[0]:match[1]])
				i++
			case '`':
				out.WriteString(path[:match[0]])
				i++
			case '\'':
				out.WriteString(path[match[1]:])
				i++
			default:
				n := int(c - '0')
				digits := 1
				if c >= '0' && c <= '9' && i+2 < len(replacement) && replacement[i+2] >= '0' && replacement[i+2] <= '9' {
					candidate := n*10 + int(replacement[i+2]-'0')
					if candidate > 0 && candidate < len(match)/2 {
						n = candidate
						digits = 2
					}
				}
				if c >= '0' && c <= '9' && n > 0 && n < len(match)/2 {
					if match[2*n] >= 0 {
						out.WriteString(path[match[2*n]:match[2*n+1]])
					}
					i += digits
				} else {
					out.WriteByte('$')
				}
			}
		}
		end = match[1]
	}
	out.WriteString(path[end:])
	return out.String(), true
}

func ApplyMappings(mappings []Mapping, path string) (string, bool) {
	for _, mapping := range mappings {
		if result, ok := mapping.Apply(path); ok {
			return result, true
		}
	}
	return path, false
}
