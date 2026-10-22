package recruit

import (
	"bytes"
	"encoding/json"
	"strings"
)

// JSONRepair says how much help a model reply needed to become a JSON object.
type JSONRepair int

const (
	// JSONClean: the reply was a JSON object as it came.
	JSONClean JSONRepair = iota
	// JSONExtracted: wrapped in prose or a code fence; the object between the first "{" and the last "}" parsed.
	JSONExtracted
	// JSONClosed: cut off by the token limit; the open string and brackets were closed (rims' repair).
	JSONClosed
	// JSONSalvaged: cut off in the middle of a value; the unfinished last element was dropped and the rest
	// closed. What follows the cut is lost, so a caller treats the result as partial.
	JSONSalvaged
	// JSONUnusable: nothing could be made of it; the object is empty.
	JSONUnusable
)

// RepairJSON turns a model reply into a JSON object, tolerating what models do: wrapping the object in
// explanations or a code fence, and being cut off by max_tokens in the middle of a string, a number or an
// array. It tries, in order: the reply as it is; the span from the first "{" to the last "}"; the tail from the
// first "{" with the open string closed, a dangling comma removed and the open brackets closed (rims'
// _safe_json_loads); and, going further than rims, the tail cut back to each earlier comma in turn (so
// `{"a":1,"b":` and `{"a":[1,2,3` give what was complete). The returned map is never nil; JSONUnusable comes
// with an empty one.
func RepairJSON(content string) (map[string]any, JSONRepair) {
	content = strings.TrimPrefix(strings.TrimSpace(content), "\ufeff")
	if content == "" {
		return map[string]any{}, JSONUnusable
	}
	if obj, ok := parseObject(content); ok {
		return obj, JSONClean
	}
	start := strings.IndexByte(content, '{')
	if start < 0 {
		return map[string]any{}, JSONUnusable
	}
	if end := strings.LastIndexByte(content, '}'); end > start {
		if obj, ok := parseObject(content[start : end+1]); ok {
			return obj, JSONExtracted
		}
	}

	partial := content[start:]
	scan := scanJSON(partial)
	closed := partial
	if scan.inString {
		closed += `"`
	}
	closed = strings.TrimRight(strings.TrimRight(closed, " \t\r\n"), ",") + closers(scan.stack)
	if obj, ok := parseObject(closed); ok {
		return obj, JSONClosed
	}
	for i := len(scan.commas) - 1; i >= 0; i-- {
		c := scan.commas[i]
		if obj, ok := parseObject(partial[:c.pos] + closers(c.stack)); ok {
			return obj, JSONSalvaged
		}
	}
	return map[string]any{}, JSONUnusable
}

func parseObject(s string) (map[string]any, bool) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(s), &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

type commaPoint struct {
	pos   int    // byte offset of a comma outside any string
	stack string // the open brackets there, outermost first
}

type jsonScan struct {
	inString bool
	stack    string
	commas   []commaPoint
}

// scanJSON walks the text once, tracking strings (with escapes) and the stack of open "{" and "[", and records
// where the commas outside strings are.
func scanJSON(s string) jsonScan {
	var sc jsonScan
	var stack []byte
	escape := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if sc.inString {
			switch {
			case escape:
				escape = false
			case ch == '\\':
				escape = true
			case ch == '"':
				sc.inString = false
			}
			continue
		}
		switch ch {
		case '"':
			sc.inString = true
		case '{', '[':
			stack = append(stack, ch)
		case '}', ']':
			if n := len(stack); n > 0 && ((ch == '}' && stack[n-1] == '{') || (ch == ']' && stack[n-1] == '[')) {
				stack = stack[:n-1]
			}
		case ',':
			sc.commas = append(sc.commas, commaPoint{pos: i, stack: string(stack)})
		}
	}
	sc.stack = string(stack)
	return sc
}

// closers is the text that closes the open brackets, innermost first.
func closers(stack string) string {
	var b bytes.Buffer
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == '{' {
			b.WriteByte('}')
		} else {
			b.WriteByte(']')
		}
	}
	return b.String()
}
