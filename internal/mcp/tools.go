package mcp

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"

	"mudp/internal/dockerx"
)

// serviceUid/serviceGid are the mudp process's own uid/gid, captured once.
// MCP write tools stamp these onto every tar header they build, so that when
// Docker extracts the archive into the bind-mounted /workspace (the host
// netdisk), the files/dirs land owned by the mudp service user rather than
// root. Without this, write_file/edit_file/upload_file/copy_file leave
// root-owned files on the host (the headers default to 0), which breaks panel
// netdisk ops and quotas. On Windows these report -1, but Windows builds never
// serve a Linux bind-mount, so the values are moot there; we clamp -1 to 0 to
// keep the tar header encodable (USTAR cannot encode negative uid/gid).
func nonNegativeUidGid() (int, int) {
	uid, gid := os.Getuid(), os.Getgid()
	if uid < 0 {
		uid = 0
	}
	if gid < 0 {
		gid = 0
	}
	return uid, gid
}

var (
	serviceUid, serviceGid = nonNegativeUidGid()
)

// maxReadFileBytes caps how much a single read_file call returns. Larger files
// should be fetched via download_file (with offset/length) or GET /mcp/{token}/files.
const maxReadFileBytes = 10 << 20 // 10 MiB

// NewContainerServer builds an MCP server that exposes operations on a single
// container. Every tool is scoped to containerID via closure capture, so an MCP
// client can never reach a different container through this server.
func NewContainerServer(ctx context.Context, dc *dockerx.Client, containerID, containerName string) *Server {
	labelContext := "Container labels: unavailable until get_info is called."
	if info, err := dc.Inspect(ctx, containerID); err == nil {
		labelContext = labelPrompt(info)
	}
	sess := &containerSession{dc: dc, containerID: containerID, name: containerName}
	tools := []Tool{
		{
			Name:        "exec_command",
			Description: labelContext + " Run a shell command inside the container and return stdout, stderr, and the exit code. Supports custom workdir, user, environment variables, and timeout.",
			Annotations: annotDestructive,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "command": { "type": "string", "description": "The shell command to execute, e.g. \"ls -la /workspace\" or \"python train.py\"." },
    "workdir": { "type": "string", "description": "Optional working directory inside the container (absolute path). Defaults to the container's working dir." },
    "user": { "type": "string", "description": "Optional user or uid[:gid] to run the command as, e.g. \"root\" or \"1000:1000\"." },
    "env": { "type": "object", "additionalProperties": { "type": "string" }, "description": "Optional extra environment variables as key-value pairs." },
    "timeout": { "type": "integer", "description": "Timeout in seconds. Default 120, max 600.", "default": 120, "minimum": 1, "maximum": 600 }
  },
  "required": ["command"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return sess.handleExec(ctx, args)
			},
		},
		{
			Name:        "read_file",
			Description: "Read the text contents of a single file inside the container (up to 10 MiB). Supports optional 1-based startLine/endLine slicing and lineNumbers for large files.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file inside the container, e.g. \"/workspace/main.py\"." },
    "startLine": { "type": "integer", "description": "Optional 1-based starting line number (inclusive).", "minimum": 1 },
    "endLine": { "type": "integer", "description": "Optional 1-based ending line number (inclusive).", "minimum": 1 },
    "lineNumbers": { "type": "boolean", "description": "If true, prefix each returned line with its 1-based line number.", "default": false }
  },
  "required": ["path"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleReadFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "write_file",
			Description: "Create, overwrite, or append to a text file inside the container. Parent directories are created automatically. Supports optional octal file mode (e.g. \"0755\" for executable scripts).",
			Annotations: annotWrite,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file to write, e.g. \"/workspace/app.py\"." },
    "content": { "type": "string", "description": "The text content to write or append." },
    "mode": { "type": "string", "description": "Optional octal file permissions, e.g. \"0755\" or \"0644\". Defaults to \"0644\"." },
    "append": { "type": "boolean", "description": "If true, append content to the existing file instead of overwriting.", "default": false }
  },
  "required": ["path", "content"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleWriteFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "edit_file",
			Description: "Make precise text edits to an existing file. Each edit's oldText must match exactly once in the file (unless replaceAll is set). Prefer this over write_file when changing a few lines in a large file.",
			Annotations: annotMutate,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file to edit." },
    "edits": {
      "type": "array",
      "description": "Ordered list of text replacements to apply.",
      "items": {
        "type": "object",
        "properties": {
          "oldText": { "type": "string", "description": "The exact text to find. Must be unique unless replaceAll is set." },
          "newText": { "type": "string", "description": "The replacement text." }
        },
        "required": ["oldText", "newText"]
      }
    },
    "replaceAll": { "type": "boolean", "description": "If true, replace every occurrence of each oldText instead of requiring a unique match.", "default": false }
  },
  "required": ["path", "edits"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleEditFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "upload_file",
			Description: "Create, overwrite, or append to a binary file from base64-encoded content (images, archives, ELF/compiled binaries). Parent directories are created automatically. Supports octal file mode (e.g. \"0755\"), chunked append (up to 64 MiB total), and optional SHA-256 verification. For files > 64 MiB, use HTTP PUT /mcp/{token}/files?path=....",
			Annotations: annotWrite,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file to write, e.g. \"/workspace/logo.png\"." },
    "content_base64": { "type": "string", "description": "The file or chunk contents as standard base64 (no data: prefix). Up to 16 MiB decoded per call." },
    "mode": { "type": "string", "description": "Optional octal file permissions, e.g. \"0755\" for executables. Defaults to \"0644\"." },
    "append": { "type": "boolean", "description": "If true, append decoded bytes to the existing file for multi-chunk binary uploads (up to 64 MiB total).", "default": false },
    "sha256": { "type": "string", "description": "Optional expected SHA-256 hex digest (of the chunk or assembled file) for integrity verification." }
  },
  "required": ["path", "content_base64"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleUploadFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "download_file",
			Description: "Read a binary or text file as base64-encoded content with MIME type and SHA-256 checksum. Supports offset/length byte-range chunking for arbitrarily large files, and returns a native MCP image content block for PNG/JPEG/GIF/WebP images (<= 4 MiB). For streaming raw binary downloads, use HTTP GET /mcp/{token}/files?path=....",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file inside the container." },
    "offset": { "type": "integer", "description": "Optional byte offset to start reading from (for chunked downloads). Default 0.", "default": 0, "minimum": 0 },
    "length": { "type": "integer", "description": "Optional maximum bytes to read in this chunk (up to 16 MiB). Defaults to 16 MiB.", "minimum": 1, "maximum": 16777216 },
    "asImage": { "type": "boolean", "description": "If true (default) and the file is a full PNG/JPEG/GIF/WebP image <= 4 MiB, also return a native MCP image content block.", "default": true }
  },
  "required": ["path"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleDownloadFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "stat_file",
			Description: "Inspect metadata for a file or directory (exists, isDir, size, mode, modTime, linkTarget) without downloading its contents. Works on stopped containers too.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path inside the container." }
  },
  "required": ["path"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleStatFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "list_files",
			Description: "List the entries (files and directories) in a directory inside the container.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute directory path to list, e.g. \"/workspace\". Defaults to \"/\".", "default": "/" }
  }
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleListFiles(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "directory_tree",
			Description: "Return a recursive directory tree up to maxDepth (default 3) and maxEntries (default 300), skipping noisy directories like .git and node_modules by default. Works on stopped containers too.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute root directory path. Defaults to \"/\".", "default": "/" },
    "maxDepth": { "type": "integer", "description": "Maximum directory depth to traverse. Default 3, max 10.", "default": 3, "minimum": 1, "maximum": 10 },
    "maxEntries": { "type": "integer", "description": "Maximum number of entries to return. Default 300, max 1000.", "default": 300, "minimum": 1, "maximum": 1000 },
    "exclude": { "type": "array", "items": { "type": "string" }, "description": "Optional directory/file names to skip. Defaults to [\".git\", \"node_modules\", \"__pycache__\"]." }
  }
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleDirectoryTree(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "mkdir",
			Description: "Create a directory (and any missing parent directories) inside the container via the Docker archive API. Works on stopped containers too.",
			Annotations: annotWrite,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute directory path to create, e.g. \"/workspace/data/raw\"." },
    "mode": { "type": "string", "description": "Optional octal permissions, e.g. \"0755\". Defaults to \"0755\"." }
  },
  "required": ["path"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleMkdir(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "copy_file",
			Description: "Copy a file or directory tree to another location inside the container. Works via the Docker archive API, so it needs no shell or coreutils inside the container.",
			Annotations: annotWrite,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "source": { "type": "string", "description": "Absolute path of the file or directory to copy." },
    "destination": { "type": "string", "description": "Absolute destination path." }
  },
  "required": ["source", "destination"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleCopyFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "move_file",
			Description: "Move or rename a file or directory inside the container. Automatically creates the destination parent directory if needed. Requires the container to be running.",
			Annotations: annotMutate,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "source": { "type": "string", "description": "Absolute path of the source file or directory." },
    "destination": { "type": "string", "description": "Absolute destination path." }
  },
  "required": ["source", "destination"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleMoveFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "delete_file",
			Description: "Delete a file or directory inside the container. Set recursive=true to remove non-empty directories. Refuses protected system root paths. Requires the container to be running.",
			Annotations: annotDestructive,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute path of the file or directory to delete." },
    "recursive": { "type": "boolean", "description": "If true, recursively delete a directory and its contents (rm -rf).", "default": false }
  },
  "required": ["path"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleDeleteFile(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "glob",
			Description: "Find files and directories by name or path pattern (supports * and **), starting from a directory. Works on stopped containers without find or a shell.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute directory to search from. Defaults to /.", "default": "/" },
    "pattern": { "type": "string", "description": "Glob pattern, e.g. \"*.go\", \"test_*\", or \"src/**/*.ts\". Defaults to *.", "default": "*" },
    "maxResults": { "type": "integer", "description": "Maximum number of matches to return. Default 500, max 2000.", "default": 500, "minimum": 1, "maximum": 2000 }
  }
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleGlob(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "search_files",
			Description: "Search for a literal text or regular expression pattern across files under a directory. Skips binary files automatically and supports context lines. Works on stopped containers without grep or a shell.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": { "type": "string", "description": "Absolute directory to search in. Defaults to /.", "default": "/" },
    "pattern": { "type": "string", "description": "The literal text or regex pattern to search for." },
    "include": { "type": "string", "description": "Optional filename glob to restrict the search to, e.g. \"*.py\"." },
    "caseInsensitive": { "type": "boolean", "description": "Match regardless of case.", "default": false },
    "regex": { "type": "boolean", "description": "Interpret pattern as a regular expression.", "default": false },
    "contextLines": { "type": "integer", "description": "Number of surrounding context lines (before/after) to include. Default 0, max 5.", "default": 0, "minimum": 0, "maximum": 5 },
    "maxResults": { "type": "integer", "description": "Maximum number of matching lines to return. Default 200, max 1000.", "default": 200, "minimum": 1, "maximum": 1000 }
  },
  "required": ["pattern"]
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleSearchFiles(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "get_logs",
			Description: "Fetch recent container logs (stdout + stderr). Supports tail limit, since timestamp/duration, optional timestamps, and case-insensitive line filtering.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "tail": { "type": "integer", "description": "Number of recent lines to return. Default 200, max 5000.", "default": 200, "minimum": 1, "maximum": 5000 },
    "since": { "type": "string", "description": "Optional start time (RFC3339 or relative duration like \"10m\", \"1h\")." },
    "timestamps": { "type": "boolean", "description": "Include timestamps on each log line. Default true.", "default": true },
    "filter": { "type": "string", "description": "Optional case-insensitive substring filter applied to returned lines." }
  }
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleGetLogs(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "get_info",
			Description: labelContext + " Return the container's inspect details: state, image, IP, ports, environment, labels, GPU settings, mounts, and networks. Read-only.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				info, err := dc.Inspect(ctx, containerID)
				if err != nil {
					return nil, err
				}
				return jsonTextResult(info)
			},
		},
		{
			Name:        "get_stats",
			Description: "Return a live resource usage snapshot for the container: CPU%, memory MB/limit/%, network RX/TX KB, block read/write KB, PIDs, and GPU utilization/VRAM (when GPU is attached).",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				return handleGetStats(ctx, dc, containerID)
			},
		},
		{
			Name:        "list_processes",
			Description: "List processes currently running inside the container (PID, CPU%, memory MB/%, command). Requires the container to be running.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				return handleListProcesses(ctx, dc, containerID, containerName)
			},
		},
		{
			Name:        "container_diff",
			Description: "Inspect filesystem changes (added, modified, deleted paths) inside the container relative to its base image. Works on stopped containers too.",
			Annotations: annotReadOnly,
			InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "maxEntries": { "type": "integer", "description": "Maximum number of changed paths to return. Default 500, max 5000.", "default": 500, "minimum": 1, "maximum": 5000 }
  }
}`),
			Handler: func(ctx context.Context, args json.RawMessage) (*CallResult, error) {
				return handleContainerDiff(ctx, dc, containerID, args)
			},
		},
		{
			Name:        "start",
			Description: "Start the container if it is stopped.",
			Annotations: annotMutate,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				if err := dc.Action(ctx, containerID, "start"); err != nil {
					return nil, err
				}
				return textResult("container started"), nil
			},
		},
		{
			Name:        "stop",
			Description: "Stop the container gracefully (SIGTERM, then SIGKILL after grace period).",
			Annotations: annotDestructive,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				if err := dc.Action(ctx, containerID, "stop"); err != nil {
					return nil, err
				}
				return textResult("container stopped"), nil
			},
		},
		{
			Name:        "restart",
			Description: "Restart the container (stop then start).",
			Annotations: annotDestructive,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				if err := dc.Action(ctx, containerID, "restart"); err != nil {
					return nil, err
				}
				return textResult("container restarted"), nil
			},
		},
		{
			Name:        "pause",
			Description: "Pause all processes inside the running container.",
			Annotations: annotMutate,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				if err := dc.Action(ctx, containerID, "pause"); err != nil {
					return nil, err
				}
				return textResult("container paused"), nil
			},
		},
		{
			Name:        "unpause",
			Description: "Resume all processes inside a paused container.",
			Annotations: annotMutate,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Handler: func(ctx context.Context, _ json.RawMessage) (*CallResult, error) {
				if err := dc.Action(ctx, containerID, "unpause"); err != nil {
					return nil, err
				}
				return textResult("container unpaused"), nil
			},
		},
	}
	name := "mudp-container"
	if containerName != "" {
		name = "mudp-" + containerName
	}
	res, tpl := containerResources()
	return NewServer(name, "1.1.0", tools).
		WithResources(res, tpl, containerResourceReader(dc, containerID)).
		WithInstructions(labelContext + " This MCP server is scoped to exactly one container. Archive-backed tools (read_file, write_file, edit_file, upload_file, download_file, stat_file, list_files, directory_tree, mkdir, copy_file, glob, search_files, container_diff) work even on stopped containers without a shell. exec_command, move_file, delete_file, get_stats, and list_processes require the container to be running. For large binary transfers (> 16 MiB), use chunked upload_file/download_file or the direct HTTP binary endpoint /mcp/{token}/files?path=....")
}

func labelPrompt(info dockerx.InspectInfo) string {
	parts := []string{}
	if info.Name != "" {
		parts = append(parts, "container="+strings.TrimPrefix(info.Name, "/"))
	}
	image := info.ImageName
	if image == "" {
		image = info.Image
	}
	if image != "" {
		parts = append(parts, "image="+image)
	}
	if info.State != "" {
		parts = append(parts, "state="+info.State)
	}
	labels := formatLabels(info.Labels)
	if labels == "" {
		labels = "none"
	}
	parts = append(parts, "labels="+labels)
	return "Container metadata from Docker labels: " + strings.Join(parts, "; ")
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if isInternalLabel(k) {
			continue
		}
		v := labels[k]
		if len(v) > 80 {
			v = v[:77] + "..."
		}
		out = append(out, k+"="+v)
	}
	return strings.Join(out, ", ")
}

func isInternalLabel(key string) bool {
	return strings.HasPrefix(key, "mudp.") ||
		strings.HasPrefix(key, "com.docker.") ||
		strings.HasPrefix(key, "desktop.docker.io/") ||
		strings.HasPrefix(key, "org.opencontainers.image.")
}

// shellQuote wraps a path in single quotes for safe inclusion in a sh -c
// command string, escaping embedded single quotes.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
