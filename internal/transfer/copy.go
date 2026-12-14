package transfer

import (
	"context"
	"io"
	"sync"
	"time"
)

type transferContextKey struct{}

type Progress struct {
	name          string
	received      int64
	total         int64
	started, done time.Time
	failed        bool
}

type Group struct {
	mu    sync.Mutex
	files []Progress
}

func (group *Group) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, transferContextKey{}, group)
}

func (group *Group) Snapshot() []Progress {
	group.mu.Lock()
	defer group.mu.Unlock()
	return append([]Progress(nil), group.files...)
}

type transferWriter struct {
	group *Group
	index int
	dst   io.Writer
}

func (w transferWriter) Write(data []byte) (int, error) {
	n, err := w.dst.Write(data)
	w.group.mu.Lock()
	w.group.files[w.index].received += int64(n)
	w.group.mu.Unlock()
	return n, err
}

func Copy(ctx context.Context, dst io.Writer, src io.Reader, name string, total int64) (int64, error) {
	group, ok := ctx.Value(transferContextKey{}).(*Group)
	if !ok {
		return io.Copy(dst, src)
	}

	group.mu.Lock()
	index := len(group.files)
	group.files = append(group.files, Progress{name: name, total: total, started: time.Now()})
	group.mu.Unlock()

	n, err := io.Copy(transferWriter{group, index, dst}, src)

	group.mu.Lock()
	group.files[index].done = time.Now()
	group.files[index].failed = err != nil || (total > 0 && n != total)
	group.mu.Unlock()
	return n, err
}
