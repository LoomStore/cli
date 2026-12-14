package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type telegramChoice struct {
	version, build, channel, path string
}

type telegramPlan struct {
	preview string
	apply   func(context.Context, io.Writer) error
}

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
	init                         tea.Cmd
	input                        textinput.Model
	viewport                     viewport.Model
	screen, cursor, versionIndex int
	width, height, back          int
	choices                      []telegramChoice
	title, body, message, action string
	job                          *tuiJob
	plan                         *telegramPlan
	canceling                    bool
	downloads                    []transferProgress
}

type tuiResult struct {
	choices []telegramChoice
	plan    *telegramPlan
	err     error
}

type tuiJob struct {
	cancel    context.CancelFunc
	mu        sync.Mutex
	output    bytes.Buffer
	downloads transfers
}

func (j *tuiJob) Write(data []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.output.Write(data)
}

func (j *tuiJob) text() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.output.String()
}

type tuiTick struct{ job *tuiJob }
type tuiFinished struct {
	job    *tuiJob
	result tuiResult
}

func interactiveCommand(args []string, out io.Writer) bool {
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

func runTUI(ctx context.Context, out io.Writer, args []string) error {
	input := textinput.New()
	input.CharLimit = 1024
	input.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	model := menuModel{ctx: ctx, input: input, viewport: viewport.New(76, 15), width: 80, height: 24}
	if len(args) != 0 {
		model.init = model.startAction(menuScreen, args...)
	}
	_, err := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(os.Stdin), tea.WithOutput(out), tea.WithAltScreen()).Run()
	return err
}

func (m menuModel) Init() tea.Cmd { return m.init }

func tickJob(job *tuiJob) tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tuiTick{job} })
}

func (m *menuModel) startJob(title string, back int, work func(context.Context, io.Writer) tuiResult) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	job := &tuiJob{cancel: cancel}
	ctx = context.WithValue(ctx, transferContextKey{}, &job.downloads)
	m.job, m.screen, m.back, m.title = job, workingScreen, back, title
	m.action = ""
	m.canceling, m.message, m.plan = false, "", nil
	m.setDownloads(nil)
	m.setBody("")
	m.viewport.GotoTop()
	return tea.Batch(tickJob(job), func() tea.Msg {
		defer cancel()
		return tuiFinished{job, work(ctx, job)}
	})
}

func (m *menuModel) startAction(back int, args ...string) tea.Cmd {
	title := args[0]
	for _, entry := range menuActions {
		if entry.command == args[0] {
			title = entry.title
			break
		}
	}
	cmd := m.startJob(title, back, func(ctx context.Context, out io.Writer) tuiResult {
		if args[0] == "update-telegram" || args[0] == "rollback-telegram" {
			plan, err := prepareTelegramAction(ctx, args, out, out)
			return tuiResult{plan: plan, err: err}
		}
		notice := startUpdateCheck(ctx, args)
		err := run(ctx, args, out, out)
		if notice != nil {
			if message := <-notice; message != "" {
				fmt.Fprintln(out, message)
			}
		}
		return tuiResult{err: err}
	})
	m.action = args[0]
	return cmd
}

func (m *menuModel) setBody(text string) {
	m.body = text
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for index, line := range lines {
		lines[index] = printable(line)
	}
	m.viewport.SetContent(ansi.Wrap(strings.Join(lines, "\n"), m.viewport.Width, ""))
}

func (m *menuModel) setDownloads(files []transferProgress) {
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
	case tuiTick:
		if m.job != msg.job {
			return m, nil
		}
		follow := m.viewport.AtBottom()
		m.setDownloads(msg.job.downloads.snapshot())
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
		m.setDownloads(msg.job.downloads.snapshot())
		result := msg.result
		if result.plan != nil && result.err == nil && !m.canceling {
			m.screen, m.plan, m.title = confirmScreen, result.plan, "Confirm Telegram installation"
			m.setBody(result.plan.preview)
		} else if len(result.choices) > 0 && result.err == nil && !m.canceling {
			m.screen, m.choices, m.versionIndex = versionsScreen, result.choices, 0
		} else {
			m.screen = resultScreen
			body := msg.job.text()
			switch {
			case m.canceling && (result.err == nil || result.err == context.Canceled):
				body += "\nCanceled. You're all set :-)\n"
			case result.err != nil:
				body += "\n" + friendlyError(m.action, result.err) + "\n"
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
			m.versionIndex = min(len(m.choices)-1, m.versionIndex+1)
		case "enter":
			choice := m.choices[m.versionIndex]
			cmd := m.startAction(versionsScreen, "rollback-telegram", "--app", choice.path, choice.build)
			return m, cmd
		}
	case confirmScreen:
		if key == "enter" {
			plan := m.plan
			action := m.action
			cmd := m.startJob("Installing Telegram", m.back, func(ctx context.Context, out io.Writer) tuiResult {
				return tuiResult{err: plan.apply(ctx, out)}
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
				choices, err := loadTelegramChoices(ctx)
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

func (m menuModel) View() string {
	heading := lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	var view strings.Builder
	fmt.Fprintf(&view, "\n  %s  %s\n\n", heading.Render("LoomStore CLI"), muted.Render(fmt.Sprintf("%s (%s) | %s", version, buildNumber, defaultEnv)))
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
		fmt.Fprintf(&view, "  Choose a Telegram build (%s)\n\n", choice.channel)
		rows := max(1, m.height-10)
		first := max(0, m.versionIndex-rows+1)
		for index := first; index < min(len(m.choices), first+rows); index++ {
			choice := m.choices[index]
			renderRow(fmt.Sprintf("%s (%s)", choice.version, choice.build), index == m.versionIndex)
		}
		fmt.Fprintf(&view, "\n  %s\n", muted.Render(fmt.Sprintf("%d of %d", m.versionIndex+1, len(m.choices))))
		keys = "↑/↓ move  |  Enter choose  |  Esc back"
	case workingScreen, confirmScreen, resultScreen:
		fmt.Fprintf(&view, "  %s\n", heading.Render(m.title))
		for _, file := range m.downloads {
			bar, metrics := file.lines(time.Now(), m.viewport.Width)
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
		fmt.Fprintf(&view, "\n  %s\n", lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render(printable(m.message)))
	}
	fmt.Fprintf(&view, "\n  %s\n", muted.Render(keys))
	return view.String()
}
