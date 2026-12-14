package tui

import (
	"fmt"
	"loomstorecli/internal/catalog"
	"net/http"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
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
