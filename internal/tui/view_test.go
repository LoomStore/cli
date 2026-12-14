package tui

import (
	"fmt"
	"loomstorecli/internal/catalog"
	"loomstorecli/internal/telegram"
	"net/http"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchErrorShowsMessageAndDetailsInTUI(t *testing.T) {
	job := &tuiJob{}
	model := menuModel{
		job: job, screen: workingScreen, action: "search",
		title: "Search add-ons", width: 80, height: 24, viewport: viewport.New(76, 15),
	}
	err := fmt.Errorf("search catalog: %w", &catalog.StatusError{Code: http.StatusNotFound})
	updated, _ := model.Update(tuiFinished{job: job, result: tuiResult{err: err}})
	view := updated.View()
	for _, line := range []string{"Couldn't load the LoomStore catalog :-(", "Details: search catalog: HTTP 404 Not Found"} {
		if !strings.Contains(view, line) {
			t.Fatalf("missing %q in result screen:\n%s", line, view)
		}
	}
}

func TestVersionsShowsArchiveChannelAtEnd(t *testing.T) {
	for channel, want := range map[string]string{
		"stable": "https://t.me/macos_stable_updates_files",
		"beta":   "https://t.me/macos_beta_updates_files",
	} {
		t.Run(channel, func(t *testing.T) {
			model := menuModel{screen: versionsScreen, height: 11,
				choices: []telegram.Choice{{Channel: channel}, {Channel: channel}},
			}
			label := "Find older builds in the official " + channel + " channel"
			if strings.Contains(model.View(), label) {
				t.Fatal("archive row is visible before reaching the end")
			}
			next, _ := model.handleKey(tea.KeyMsg{Type: tea.KeyDown})
			model = next.(menuModel)
			if !strings.Contains(model.View(), want) {
				t.Fatal("archive link should be visible with the last build selected")
			}
			next, _ = model.handleKey(tea.KeyMsg{Type: tea.KeyDown})
			model = next.(menuModel)
			if view := model.View(); !strings.Contains(view, label) || !strings.Contains(view, "Enter open channel") ||
				!strings.Contains(view, "\x1b]8;;"+want+"\x1b\\"+want+"\x1b]8;;\x1b\\") {
				t.Fatalf("archive row is missing or not selected:\n%s", view)
			}
			next, open := model.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
			if next.(menuModel).screen != versionsScreen || open == nil {
				t.Fatal("archive selection should open a link and keep the version picker")
			}
			if got := telegram.ArchivesChannelURL(channel); got != want {
				t.Fatalf("archive link = %q, want %q", got, want)
			}
		})
	}
}
