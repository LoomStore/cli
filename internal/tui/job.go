package tui

import (
	"bytes"
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"io"
	"loomstorecli/internal/telegram"
	"loomstorecli/internal/transfer"
	"sync"
	"time"
)

type tuiResult struct {
	choices []telegram.Choice
	plan    *telegram.Plan
	err     error
}

type tuiJob struct {
	cancel    context.CancelFunc
	mu        sync.Mutex
	output    bytes.Buffer
	downloads transfer.Group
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

func tickJob(job *tuiJob) tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tuiTick{job} })
}

func (m *menuModel) startJob(title string, back int, work func(context.Context, io.Writer) tuiResult) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	job := &tuiJob{cancel: cancel}
	ctx = job.downloads.WithContext(ctx)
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
		result, err := m.app.Execute(ctx, args, out, out)
		if result.UpdateNotice != "" {
			fmt.Fprintln(out, result.UpdateNotice)
		}
		return tuiResult{plan: result.Plan, err: err}
	})
	m.action = args[0]
	return cmd
}
