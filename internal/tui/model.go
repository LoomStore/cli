package tui

import (
	"context"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"io"
	"loomstorecli/internal/cli"
	"loomstorecli/internal/telegram"
	"loomstorecli/internal/terminal"
	"loomstorecli/internal/transfer"
	"os/exec"
	"strings"
)

type menuAction struct {
	title, command, prompt string
}

var menuActions = []menuAction{
	{"Search add-ons", "search", "Search query (leave blank to browse)"},
	{"Download an add-on", "download", "Add-on slug"},
	{"Check add-on versions", "outdated", "Installed add-ons as slug=version pairs"},
	{"Update Telegram", "update-telegram", ""},
	{"Choose a Telegram version", "rollback-telegram", ""},
	{"Quit", "", ""},
}

const (
	menuScreen = iota
	inputScreen
	versionsScreen
	workingScreen
	confirmScreen
	resultScreen
)

type menuModel struct {
	ctx                          context.Context
	app                          cli.App
	init                         tea.Cmd
	input                        textinput.Model
	viewport                     viewport.Model
	screen, cursor, versionIndex int
	width, height, back          int
	choices                      []telegram.Choice
	title, body, message, action string
	job                          *tuiJob
	plan                         *telegram.Plan
	canceling                    bool
	downloads                    []transfer.Progress
}

type archiveChannelResult struct {
	url string
	err error
}

func (m menuModel) Init() tea.Cmd { return m.init }

func (m *menuModel) setBody(text string) {
	m.body = text
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for index, line := range lines {
		lines[index] = terminal.PlainText(line)
	}
	m.viewport.SetContent(ansi.Wrap(strings.Join(lines, "\n"), m.viewport.Width, ""))
}

func (m *menuModel) setDownloads(files []transfer.Progress) {
	m.downloads = files
	m.viewport.Height = max(1, m.height-10-3*len(files))
}

func (m menuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		m.input.Width = max(10, m.width-8)
		m.viewport.Width = max(12, m.width-4)
		m.setDownloads(m.downloads)
		m.setBody(m.body)
	case archiveChannelResult:
		if m.screen == versionsScreen && msg.err != nil {
			m.message = "Couldn't open the channel :-( Open it here | " + msg.url
		}
		return m, nil
	case tuiTick:
		if m.job != msg.job {
			return m, nil
		}
		follow := m.viewport.AtBottom()
		m.setDownloads(msg.job.downloads.Snapshot())
		if body := msg.job.text(); body != m.body {
			m.setBody(body)
		}
		if follow {
			m.viewport.GotoBottom()
		}
		return m, tickJob(msg.job)
	case tuiFinished:
		if m.job != msg.job {
			return m, nil
		}
		m.job = nil
		m.setDownloads(msg.job.downloads.Snapshot())
		result := msg.result
		if result.plan != nil && result.err == nil && !m.canceling {
			m.screen, m.plan, m.title = confirmScreen, result.plan, "Confirm Telegram installation"
			m.setBody(result.plan.Preview)
		} else if len(result.choices) > 0 && result.err == nil && !m.canceling {
			m.screen, m.choices, m.versionIndex = versionsScreen, result.choices, 0
		} else {
			m.screen = resultScreen
			body := msg.job.text()
			switch {
			case m.canceling && (result.err == nil || result.err == context.Canceled):
				body += "\nCanceled. You're all set :-)\n"
			case result.err != nil:
				body += "\n" + cli.FriendlyError(m.action, result.err) + "\n"
			case m.action == "download":
				body += "\nYour download is ready :-)\n"
			}
			m.setBody(body)
		}
		m.viewport.GotoTop()
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	if m.screen == inputScreen {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if m.screen == confirmScreen || m.screen == resultScreen || m.screen == workingScreen {
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m menuModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if (key == "esc" || key == "ctrl+c") && m.job != nil {
		m.canceling = true
		m.job.cancel()
		return m, nil
	}
	if key == "ctrl+c" || (key == "esc" && m.screen == menuScreen) {
		return m, tea.Quit
	}
	if key == "esc" {
		switch m.screen {
		case confirmScreen:
			m.screen, m.plan, m.message = m.back, nil, "Canceled. Telegram stays as it is :-)"
		case resultScreen:
			return m.returnToPrevious()
		default:
			m.screen, m.message = menuScreen, ""
		}
		m.input.Blur()
		return m, nil
	}
	switch m.screen {
	case menuScreen:
		return m.updateMenu(key)
	case inputScreen:
		if key == "enter" {
			return m.submitInput()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	case versionsScreen:
		switch key {
		case "up", "k":
			m.versionIndex = max(0, m.versionIndex-1)
		case "down", "j":
			m.versionIndex = min(len(m.choices), m.versionIndex+1)
		case "enter":
			if m.versionIndex == len(m.choices) {
				link := telegram.ArchivesChannelURL(m.choices[0].Channel)
				m.message = ""
				return m, func() tea.Msg {
					return archiveChannelResult{url: link, err: exec.CommandContext(m.ctx, "/usr/bin/open", link).Run()}
				}
			}
			choice := m.choices[m.versionIndex]
			cmd := m.startAction(versionsScreen, "rollback-telegram", "--app", choice.Path, choice.Build)
			return m, cmd
		}
	case confirmScreen:
		if key == "enter" {
			plan := m.plan
			action := m.action
			cmd := m.startJob("Installing Telegram", m.back, func(ctx context.Context, out io.Writer) tuiResult {
				return tuiResult{err: plan.Apply(ctx, out)}
			})
			m.action = action
			return m, cmd
		}
	case resultScreen:
		if key == "enter" {
			return m.returnToPrevious()
		}
	}
	if m.screen == confirmScreen || m.screen == resultScreen || m.screen == workingScreen {
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m menuModel) returnToPrevious() (tea.Model, tea.Cmd) {
	m.screen, m.message = m.back, ""
	if m.screen == inputScreen {
		cmd := m.input.Focus()
		return m, cmd
	}
	return m, nil
}

func (m menuModel) updateMenu(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.cursor = (m.cursor + len(menuActions) - 1) % len(menuActions)
	case "down", "j":
		m.cursor = (m.cursor + 1) % len(menuActions)
	case "q":
		return m, tea.Quit
	case "enter":
		m.message = ""
		entry := menuActions[m.cursor]
		switch entry.command {
		case "":
			return m, tea.Quit
		case "update-telegram":
			cmd := m.startAction(menuScreen, entry.command)
			return m, cmd
		case "rollback-telegram":
			cmd := m.startJob("Looking up available Telegram builds", menuScreen, func(ctx context.Context, _ io.Writer) tuiResult {
				choices, err := m.app.TelegramChoices(ctx)
				return tuiResult{choices: choices, err: err}
			})
			return m, cmd
		default:
			m.screen = inputScreen
			m.input.Reset()
			cmd := m.input.Focus()
			return m, cmd
		}
	}
	return m, nil
}

func (m menuModel) submitInput() (tea.Model, tea.Cmd) {
	entry := menuActions[m.cursor]
	value := strings.TrimSpace(m.input.Value())
	if value == "" && entry.command != "search" {
		m.message = "Add a value and give it another go :-)"
		return m, nil
	}
	args := []string{entry.command, "--"}
	if entry.command == "outdated" {
		args = append(args, strings.Fields(value)...)
	} else if value != "" {
		args = append(args, value)
	}
	m.input.Blur()
	cmd := m.startAction(inputScreen, args...)
	return m, cmd
}
