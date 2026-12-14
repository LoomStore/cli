package tui

import (
	"context"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"io"
	"loomstorecli/internal/cli"
	"os"
)

func Interactive(args []string, out io.Writer) bool {
	terminal, ok := out.(*os.File)
	if !ok || !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(terminal.Fd()) {
		return false
	}
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "help", "version", "-h", "-help", "--help", "--version":
		return false
	}
	for _, arg := range args[1:] {
		switch arg {
		case "--":
			return true
		case "-h", "-help", "--help":
			return false
		}
	}
	return true
}

func Run(ctx context.Context, app cli.App, out io.Writer, args []string) error {
	input := textinput.New()
	input.CharLimit = 1024
	input.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	model := menuModel{ctx: ctx, app: app, input: input, viewport: viewport.New(76, 15), width: 80, height: 24}
	if len(args) != 0 {
		model.init = model.startAction(menuScreen, args...)
	}
	_, err := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(os.Stdin), tea.WithOutput(out), tea.WithAltScreen()).Run()
	return err
}
