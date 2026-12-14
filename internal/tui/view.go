package tui

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
	"loomstorecli/internal/terminal"
	"strings"
	"time"
)

func (m menuModel) View() string {
	heading := lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	var view strings.Builder
	fmt.Fprintf(&view, "\n  %s  %s\n\n", heading.Render("LoomStore CLI"), muted.Render(fmt.Sprintf("%s (%s) | %s", m.app.Version, m.app.BuildNumber, m.app.DefaultEnv)))
	renderRow := func(label string, active bool) {
		if active {
			fmt.Fprintf(&view, "  %s\n", heading.Render("❯ "+label))
		} else {
			fmt.Fprintf(&view, "    %s\n", label)
		}
	}
	var keys string
	switch m.screen {
	case menuScreen:
		for i, entry := range menuActions {
			renderRow(entry.title, i == m.cursor)
		}
		keys = "↑/↓ move  |  Enter select  |  Esc quit"
	case inputScreen:
		fmt.Fprintf(&view, "  %s\n\n  %s\n", menuActions[m.cursor].prompt, m.input.View())
		keys = "Enter run  |  Esc back"
	case versionsScreen:
		choice := m.choices[m.versionIndex]
		fmt.Fprintf(&view, "  Choose a Telegram build (%s)\n\n", choice.Channel)
		rows := max(1, m.height-10)
		first := max(0, m.versionIndex-rows+1)
		for index := first; index < min(len(m.choices), first+rows); index++ {
			choice := m.choices[index]
			renderRow(fmt.Sprintf("%s (%s)", choice.Version, choice.Build), index == m.versionIndex)
		}
		fmt.Fprintf(&view, "\n  %s\n", muted.Render(fmt.Sprintf("%d of %d", m.versionIndex+1, len(m.choices))))
		keys = "↑/↓ move  |  Enter choose  |  Esc back"
	case workingScreen, confirmScreen, resultScreen:
		fmt.Fprintf(&view, "  %s\n", heading.Render(m.title))
		for _, file := range m.downloads {
			bar, metrics := file.Lines(time.Now(), m.viewport.Width)
			fmt.Fprintf(&view, "\n  %s\n  %s\n", heading.Render(bar), muted.Render(metrics))
		}
		if m.body != "" || m.screen != workingScreen {
			fmt.Fprintf(&view, "\n%s\n", lipgloss.NewStyle().PaddingLeft(2).Render(m.viewport.View()))
		}
		switch m.screen {
		case confirmScreen:
			keys = "Enter install  |  Esc cancel  |  ↑/↓ scroll"
		case workingScreen:
			keys = "One moment…  |  Esc cancel"
			if m.canceling {
				keys = "Canceling…"
			}
		case resultScreen:
			keys = "Enter/Esc back  |  ↑/↓ scroll"
		}
	}
	if m.message != "" {
		fmt.Fprintf(&view, "\n  %s\n", lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render(terminal.PlainText(m.message)))
	}
	fmt.Fprintf(&view, "\n  %s\n", muted.Render(keys))
	return view.String()
}
