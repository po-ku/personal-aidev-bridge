package cursor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/axsh/arctic-tern/shared/libs/go/codingagent"
)

// stderrTailBytes is the stderr excerpt kept for the error event (the end of the output is kept).
const stderrTailBytes = 4 << 10

var errWorkDirRequired = errors.New("cursor: work dir is required")

// runTurn starts one CLI process and streams its events.
// onChatID is called with the chat ID when the stream reports it.
// onDone is called after the process has exited and before the channel is closed.
// The caller must drain the channel until it is closed.
//
// Unix only: the process runs in its own process group so that a kill also stops
// the children the CLI starts.
func runTurn(
	ctx context.Context,
	a *CursorAdapter,
	cfg *codingagent.SessionConfig,
	args []string,
	onChatID func(string),
	onDone func(),
) (<-chan codingagent.StreamEvent, error) {
	if cfg.WorkDir == "" {
		return nil, errWorkDirRequired
	}

	var procCtx context.Context
	var cancel context.CancelFunc
	if cfg.MaxExecutionSeconds > 0 {
		procCtx, cancel = context.WithTimeout(ctx, time.Duration(cfg.MaxExecutionSeconds)*time.Second)
	} else {
		procCtx, cancel = context.WithCancel(ctx)
	}

	cmd := exec.CommandContext(procCtx, a.cliPath, args...)
	cmd.Dir = cfg.WorkDir
	cmd.Env = buildEnv(cfg.EnvVars)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killTurn(cmd) }
	stderr := &tailBuffer{max: stderrTailBytes}
	cmd.Stderr = stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("cursor: stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("cursor: start agent: %w", err)
	}
	a.track(cmd)
	a.logger.Debug("cursor turn started", "work_dir", cfg.WorkDir, "arg_count", len(args))

	ch := make(chan codingagent.StreamEvent)
	go func() {
		defer cancel()
		// emit returns false when the caller's context ends before the event is taken.
		emit := func(ev codingagent.StreamEvent) bool {
			select {
			case ch <- ev:
				return true
			case <-ctx.Done():
				return false
			}
		}

		scanner := codingagent.NewLargeLineScanner(stdout, cfg.ScannerMaxTokenBytes)
	readLoop:
		for scanner.Scan() {
			line := scanner.Text()
			a.logger.Trace("cursor stdout line", "line", line)
			events, chatID, err := parseLine([]byte(line))
			if err != nil {
				a.logger.Warn("skipped undecodable stream line", "error", err.Error())
				if !emit(errorEvent(err)) {
					break readLoop
				}
				continue
			}
			if chatID != "" {
				onChatID(chatID)
			}
			for _, ev := range events {
				if ev.Type == codingagent.EventToolResult {
					ev.Content = codingagent.TruncateToolResult(ev.Content, cfg.MaxToolResultBytes)
				}
				if !emit(ev) {
					break readLoop
				}
			}
		}

		// Nobody reads the output any more: stop the process so that Wait cannot block on it.
		scanErr := scanner.Err()
		if ctx.Err() != nil || scanErr != nil {
			cancel()
		}
		waitErr := cmd.Wait()
		a.untrack(cmd)

		switch {
		case ctx.Err() != nil:
			emit(errorEvent(fmt.Errorf("cursor: turn stopped: %w", context.Cause(ctx))))
		case errors.Is(context.Cause(procCtx), context.DeadlineExceeded):
			emit(errorEvent(fmt.Errorf("cursor: turn exceeded %d seconds", cfg.MaxExecutionSeconds)))
		case scanErr != nil:
			emit(errorEvent(fmt.Errorf("cursor: read stdout: %w", scanErr)))
		case waitErr != nil:
			emit(errorEvent(fmt.Errorf("cursor: agent exited: %w: stderr: %s", waitErr, stderr.String())))
		}

		a.logger.Debug("cursor turn finished")
		onDone()
		close(ch)
	}()

	return ch, nil
}

// errorEvent builds an EventError with Content set so agentservice SSE and the
// Web UI can show the message (StreamEvent.Error is json:"-" and is dropped).
func errorEvent(err error) codingagent.StreamEvent {
	return codingagent.StreamEvent{
		Type:    codingagent.EventError,
		Content: err.Error(),
		Error:   err,
	}
}

// killTurn sends SIGKILL to the whole process group of a turn started by runTurn.
func killTurn(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil // already exited
	}
	return err
}

// buildEnv returns os.Environ() plus extra. On a duplicate key, the value in extra wins.
func buildEnv(extra map[string]string) []string {
	env := os.Environ()
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

// tailBuffer keeps the last max bytes written to it. exec copies stderr in a goroutine that
// Wait joins, so String is safe to call after Wait returns.
type tailBuffer struct {
	max int
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.max; over > 0 {
		b.buf = b.buf[over:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string { return string(b.buf) }
