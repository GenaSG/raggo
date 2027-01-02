package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

const maxSectionLen = 200

var (
	mdImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

func isMarkdown(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// addSections sets each chunk's Section to the heading path in effect where
// the chunk starts, for example "xproto > Functions > func GrabKey".
func addSections(text string, chunks []Chunk) {
	lines := strings.Split(text, "\n")
	sections := make([]string, len(lines)+2) // indexed by 1-based line number
	var stack []string
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		} else if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
		} else if level, title := parseHeading(line); level > 0 {
			if level > len(stack) {
				level = len(stack) + 1
			}
			stack = append(stack[:level-1], title)
		}
		sections[i+1] = joinSection(stack)
	}
	for i := range chunks {
		if l := chunks[i].StartLine; l >= 1 && l < len(sections) {
			chunks[i].Section = sections[l]
		}
	}
}

// parseHeading recognises ATX headings ("## Title") and returns the level and
// the title with links and images reduced to their visible text.
func parseHeading(line string) (int, string) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(line) || line[level] != ' ' {
		return 0, ""
	}
	title := mdImage.ReplaceAllString(line[level:], "")
	title = mdLink.ReplaceAllString(title, "$1")
	title = strings.Join(strings.Fields(strings.ReplaceAll(title, `\`, "")), " ")
	title = strings.TrimSpace(strings.TrimRight(title, "# "))
	if title == "" {
		return 0, ""
	}
	return level, title
}

func joinSection(stack []string) string {
	s := strings.Join(stack, " > ")
	if len(s) > maxSectionLen {
		s = s[:maxSectionLen]
	}
	return s
}
