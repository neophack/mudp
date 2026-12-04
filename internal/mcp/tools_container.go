package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/kballard/go-shellquote"
	"mudp/internal/dockerx"
)

// containerSession caches lightweight per-container runtime probes (such as
// whether /bin/bash exists) so repeated exec_command calls do not incur an
// extra docker exec round-trip every time.
type containerSession struct {
	dc          *dockerx.Client
	containerID string
	name        string

	shellOnce sync.Once
	shellPath string
}

func (cs *containerSession) shell(ctx context.Context) string {
	cs.shellOnce.Do(func() {
		cs.shellPath = "/bin/sh"
		if _, err := cs.dc.Exec(ctx, cs.containerID, []string{"test", "-x", "/bin/bash"}, "", nil); err == nil {
			cs.shellPath = "/bin/bash"
		}
	})
	return cs.shellPath
}

// --- exec_command ---

type execArgs struct {
	Command string            `json:"command"`
	Workdir string            `json:"workdir"`
	Timeout int               `json:"timeout"`
	User    string            `json:"user"`
	Env     map[string]string `json:"env"`
}

func (cs *containerSession) handleExec(ctx context.Context, raw json.RawMessage) (*CallResult, error) {
	var p execArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Command) == "" {
		return errorResult("command is required"), nil
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 120
	}
	if timeout > 600 {
		timeout = 600
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	cmd := p.Command
	shell := cs.shell(ctx)
	if strings.TrimSpace(p.Workdir) != "" {
		cmd = fmt.Sprintf("cd %s && %s", shellquote.Join(p.Workdir), p.Command)
	}
	var envList []string
	if len(p.Env) > 0 {
		keys := make([]string, 0, len(p.Env))
		for k := range p.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			envList = append(envList, k+"="+p.Env[k])
		}
	}
	result, err := cs.dc.Exec(ctx, cs.containerID, []string{shell, "-c", cmd}, strings.TrimSpace(p.User), envList)
	if err != nil {
		if result.ExitCode != 0 || result.Stdout != "" || result.Stderr != "" {
			return execResultText(result), nil
		}
		return nil, err
	}
	return execResultText(result), nil
}

func execResultText(r dockerx.ExecResult) *CallResult {
	var b strings.Builder
	if r.Stdout != "" {
		b.WriteString(r.Stdout)
	}
	if r.Stderr != "" {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("[stderr]\n")
		b.WriteString(r.Stderr)
	}
	fmt.Fprintf(&b, "\n[exit code] %d", r.ExitCode)
	return textResult(strings.TrimSpace(b.String()))
}

// --- read_file (with optional line range & line numbers) ---

type readArgs struct {
	Path        string `json:"path"`
	StartLine   int    `json:"startLine"`
	EndLine     int    `json:"endLine"`
	LineNumbers bool   `json:"lineNumbers"`
}

func handleReadFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p readArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	rc, stat, err := dc.ContainerFileDownload(ctx, id, p.Path)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if stat.Mode.IsDir() {
		return errorResult("path is a directory; use list_files instead"), nil
	}
	data, err := readArchiveFile(rc, stat.Name, maxReadFileBytes)
	if err != nil {
		return nil, err
	}
	text := string(data)
	if p.StartLine <= 0 && p.EndLine <= 0 && !p.LineNumbers {
		return textResult(text), nil
	}
	return textResult(sliceLines(text, p.StartLine, p.EndLine, p.LineNumbers)), nil
}

func sliceLines(text string, startLine, endLine int, withNumbers bool) string {
	lines := strings.Split(text, "\n")
	total := len(lines)
	if startLine <= 0 {
		startLine = 1
	}
	if endLine <= 0 || endLine > total {
		endLine = total
	}
	if startLine > total || startLine > endLine {
		return ""
	}
	sub := lines[startLine-1 : endLine]
	if !withNumbers {
		return strings.Join(sub, "\n")
	}
	var b strings.Builder
	for i, line := range sub {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%d: %s", startLine+i, line)
	}
	return b.String()
}

// --- write_file (with optional mode & append) ---

type writeArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Mode    string `json:"mode"`
	Append  bool   `json:"append"`
}

func handleWriteFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p writeArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	p.Path = path.Clean(p.Path)
	mode, err := ParseFileMode(p.Mode, 0o644)
	if err != nil {
		return errorResult(err.Error()), nil
	}

	payload := []byte(p.Content)
	if p.Append {
		if rc, stat, dlErr := dc.ContainerFileDownload(ctx, id, p.Path); dlErr == nil {
			defer rc.Close()
			if stat.Mode.IsDir() {
				return errorResult("path is a directory; cannot append"), nil
			}
			existing, readErr := readArchiveFile(rc, stat.Name, maxReadFileBytes)
			if readErr != nil {
				return nil, readErr
			}
			combined := make([]byte, len(existing)+len(payload))
			copy(combined, existing)
			copy(combined[len(existing):], payload)
			payload = combined
		}
	}

	tarBytes := BuildPathTarWithMode(p.Path, payload, mode)
	if err := dc.ContainerFileUpload(ctx, id, "/", bytes.NewReader(tarBytes)); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("wrote %d bytes to %s (mode %04o)", len(p.Content), p.Path, mode)), nil
}

// --- list_files ---

type listArgs struct {
	Path string `json:"path"`
}

func handleListFiles(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p listArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	target := strings.TrimSpace(p.Path)
	if target == "" {
		target = "/"
	}
	entries, err := dc.ContainerFileList(ctx, id, target)
	if err != nil {
		return nil, err
	}
	return jsonTextResult(entries)
}

// --- get_logs (with tail, since, timestamps, filter) ---

type logsArgs struct {
	Tail       int    `json:"tail"`
	Since      string `json:"since"`
	Timestamps *bool  `json:"timestamps"`
	Filter     string `json:"filter"`
}

func handleGetLogs(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p logsArgs
	_ = parseArgs(raw, &p)
	tail := p.Tail
	if tail <= 0 {
		tail = 200
	}
	if tail > 5000 {
		tail = 5000
	}
	timestamps := true
	if p.Timestamps != nil {
		timestamps = *p.Timestamps
	}
	since := strings.TrimSpace(p.Since)
	// Fast path when using defaults and no since/timestamps override: use dc.Logs.
	var logs string
	var err error
	if since == "" && timestamps {
		logs, err = dc.Logs(ctx, id, tail)
	} else {
		logs, err = fetchFilteredLogs(ctx, dc, id, tail, since, timestamps)
	}
	if err != nil {
		return nil, err
	}
	if f := strings.TrimSpace(p.Filter); f != "" {
		lowerF := strings.ToLower(f)
		var matched []string
		for _, line := range strings.Split(logs, "\n") {
			if strings.Contains(strings.ToLower(line), lowerF) {
				matched = append(matched, line)
			}
		}
		logs = strings.Join(matched, "\n")
	}
	return textResult(logs), nil
}

func fetchFilteredLogs(ctx context.Context, dc *dockerx.Client, id string, tail int, since string, timestamps bool) (string, error) {
	inspect, err := dc.Raw().ContainerInspect(ctx, id)
	if err != nil {
		return "", err
	}
	rc, err := dc.Raw().ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: timestamps,
		Since:      since,
		Tail:       fmt.Sprintf("%d", tail),
	})
	if err != nil {
		return "", err
	}
	defer rc.Close()
	if inspect.Config != nil && inspect.Config.Tty {
		out, err := io.ReadAll(rc)
		return string(out), err
	}
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, rc); err != nil {
		return "", err
	}
	var b strings.Builder
	if stderr.Len() > 0 {
		b.WriteString(stderr.String())
	}
	b.WriteString(stdout.String())
	return b.String(), nil
}

// --- get_stats ---

func handleGetStats(ctx context.Context, dc *dockerx.Client, id string) (*CallResult, error) {
	gpuSpec, _ := dc.ContainerLabel(ctx, id, "mudp.gpu")
	sample, err := dc.SampleStatsWithGPU(ctx, id, gpuSpec)
	if err != nil {
		return nil, err
	}
	return jsonTextResult(sample)
}

// --- list_processes ---

func handleListProcesses(ctx context.Context, dc *dockerx.Client, id, name string) (*CallResult, error) {
	procs, err := dc.ContainerTop(ctx, dockerx.Container{ID: id, Name: name})
	if err != nil {
		return nil, err
	}
	return jsonTextResult(procs)
}

// --- container_diff ---

type diffArgs struct {
	MaxEntries int `json:"maxEntries"`
}

func handleContainerDiff(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p diffArgs
	_ = parseArgs(raw, &p)
	limit := p.MaxEntries
	if limit <= 0 {
		limit = 500
	}
	if limit > 5000 {
		limit = 5000
	}
	changes, err := dc.Raw().ContainerDiff(ctx, id)
	if err != nil {
		return nil, err
	}
	var added, modified, deleted []string
	truncated := false
	total := len(changes)
	for i, ch := range changes {
		if i >= limit {
			truncated = true
			break
		}
		switch ch.Kind {
		case container.ChangeModify:
			modified = append(modified, ch.Path)
		case container.ChangeAdd:
			added = append(added, ch.Path)
		case container.ChangeDelete:
			deleted = append(deleted, ch.Path)
		}
	}
	if added == nil {
		added = []string{}
	}
	if modified == nil {
		modified = []string{}
	}
	if deleted == nil {
		deleted = []string{}
	}
	return jsonTextResult(map[string]any{
		"total":     total,
		"truncated": truncated,
		"added":     added,
		"modified":  modified,
		"deleted":   deleted,
	})
}
