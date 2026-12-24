package main

import (
	"regexp"
	"strings"
)

var (
	camelWords = regexp.MustCompile(`[A-Z]?[a-z0-9]+|[A-Z]+`)
	separators = regexp.MustCompile(`[^A-Za-z0-9]+`)
	// Go writes these words in capitals.
	initialisms = map[string]string{"api": "API", "id": "ID", "ids": "IDs", "url": "URL", "vin": "VIN", "qr": "QR", "ip": "IP", "cmr": "CMR", "nurtw": "NURTW", "pod": "POD"}
)

func title(word string) string {
	lower := strings.ToLower(word)
	if v, ok := initialisms[lower]; ok {
		return v
	}
	return strings.ToUpper(lower[:1]) + lower[1:]
}

// exported is the Go name of a field or operation: riderIds -> RiderIDs.
func exported(name string) string {
	var b strings.Builder
	for _, part := range separators.Split(name, -1) {
		for _, w := range camelWords.FindAllString(part, -1) {
			b.WriteString(title(w))
		}
	}
	return b.String()
}

// local is exported with a small first word: jobId -> jobID.
func local(name string) string {
	words := camelWords.FindAllString(name, -1)
	return strings.ToLower(words[0]) + exported(strings.Join(words[1:], "_"))
}

// member is the Go name of an enum value: PACKAGE_ASSIGNED -> PackageAssigned,
// jobs:read -> JobsRead.
func member(value string) string {
	var b strings.Builder
	for _, w := range separators.Split(value, -1) {
		if w != "" {
			b.WriteString(title(w))
		}
	}
	return b.String()
}

// pathName is the type name of an event: job.request_closed -> JobRequestClosed.
func pathName(eventType string) string { return member(eventType) }

// comment writes text as Go comment lines. Lines of a table or of a code
// block are indented, so that godoc keeps them as they are.
func comment(text, indent string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "**", ""))
	if text == "" {
		return ""
	}
	var b strings.Builder
	code, blank := false, false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		switch {
		// Markdown's fence: godoc has indented lines instead.
		case strings.HasPrefix(line, "```"):
			code = !code
			continue
		case line == "":
			if !blank {
				b.WriteString(indent + "//\n")
			}
		case code || strings.HasPrefix(line, "|"):
			b.WriteString(indent + "//\t" + line + "\n")
		default:
			b.WriteString(indent + "// " + line + "\n")
		}
		blank = line == ""
	}
	return b.String()
}
