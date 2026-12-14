package telegram

import (
	"html"
	"loomstorecli/internal/terminal"
	"regexp"
	"strings"
)

var (
	telegramNotesBreak = regexp.MustCompile(`(?i)<(?:br\s*/?|/p|/li|/div)\s*>`)
	telegramNotesTag   = regexp.MustCompile(`(?i)</?[a-z][^>]*>`)
)

func telegramNotes(description string) string {
	description = telegramNotesBreak.ReplaceAllString(description, "\n")
	description = html.UnescapeString(telegramNotesTag.ReplaceAllString(description, ""))
	lines := strings.Split(description, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimSpace(terminal.PlainText(line))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
