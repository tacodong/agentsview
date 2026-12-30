package secrets

import "strings"

// RedactDiff is Redact for unified diff or patch text. The marker that starts
// each diff line breaks up a secret that spans lines, such as a private key
// block, so RedactDiff also scans the old and new sides without their markers
// and masks what it finds there. Lines between the parts of such a secret are
// masked with it.
func RedactDiff(diff string) string {
	spans := maskableSpans(diff, false)
	for _, marker := range []byte{'-', '+'} {
		side, offsets := diffSide(diff, marker)
		for _, m := range maskableSpans(side, false) {
			m.Start, m.End = offsets[m.Start], offsets[m.End-1]+1
			spans = append(spans, m)
		}
	}
	sortMatches(spans)
	return redactSpans(diff, spans)
}

// diffSide returns the context lines of diff and the lines that start with
// marker, without their leading space or marker and without "@@" hunk headers.
// offsets[i] is the position in diff of byte i of the returned text.
func diffSide(diff string, marker byte) (string, []int) {
	var side strings.Builder
	offsets := make([]int, 0, len(diff))
	pos := 0
	for line := range strings.Lines(diff) {
		start := pos
		pos += len(line)
		if strings.HasPrefix(line, "@@") {
			continue
		}
		switch line[0] {
		case marker, ' ':
			start++
		case '-', '+':
			continue
		}
		side.WriteString(diff[start:pos])
		for i := start; i < pos; i++ {
			offsets = append(offsets, i)
		}
	}
	return side.String(), offsets
}
