package mcp

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kballard/go-shellquote"
	"mudp/internal/dockerx"
)

// Binary transfer limits for JSON-RPC tool calls. Larger transfers can use
// chunked upload_file (append=true) / download_file (offset+length) or the
// direct HTTP streaming endpoint /mcp/{token}/files.
const (
	maxBinaryFileBytes    = 16 << 20 // 16 MiB per single JSON-RPC chunk
	maxChunkedBinaryBytes = 64 << 20 // 64 MiB max assembled size for append mode
	maxInlineImageBytes   = 4 << 20  // 4 MiB max for native MCP image content block
)

// Result caps keep a single glob/search/tree call bounded when pointed at a
// large directory tree.
const (
	defaultGlobResults   = 500
	maxGlobResults       = 2000
	defaultSearchResults = 200
	maxSearchResults     = 1000
	maxSearchFileBytes   = 5 << 20 // skip files larger than 5 MiB during search
	defaultTreeDepth     = 3
	maxTreeDepth         = 10
	defaultTreeEntries   = 300
	maxTreeEntries       = 1000
)

// --- tar & mode helpers (shared with server HTTP binary file endpoints) ---

// ParseFileMode parses an octal permission string like "0755" or "644" into a
// POSIX mode bitmask. Empty input returns fallback.
func ParseFileMode(raw string, fallback int64) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseInt(raw, 8, 64)
	if err != nil || v < 0 || v > 0o7777 {
		return 0, fmt.Errorf("invalid octal file mode %q", raw)
	}
	return v, nil
}

// buildPathTar constructs an in-memory tar with default 0644 permissions.
func buildPathTar(fullPath string, content []byte) []byte {
	return BuildPathTarWithMode(fullPath, content, 0o644)
}

// BuildPathTarWithMode constructs an in-memory tar that, when uploaded via
// CopyToContainer to "/", reproduces every ancestor directory and writes
// content at fullPath with the requested file mode and service uid/gid.
func BuildPathTarWithMode(fullPath string, content []byte, mode int64) []byte {
	cleaned := strings.TrimPrefix(path.Clean(fullPath), "/")
	if mode <= 0 {
		mode = 0o644
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	segments := strings.Split(cleaned, "/")
	for i := 1; i < len(segments); i++ {
		dirName := strings.Join(segments[:i], "/") + "/"
		_ = tw.WriteHeader(&tar.Header{
			Name:     dirName,
			Mode:     0o755,
			Typeflag: tar.TypeDir,
			Uid:      serviceUid,
			Gid:      serviceGid,
		})
	}
	_ = tw.WriteHeader(&tar.Header{
		Name:     cleaned,
		Mode:     mode,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
		Uid:      serviceUid,
		Gid:      serviceGid,
	})
	_, _ = tw.Write(content)
	_ = tw.Close()
	return buf.Bytes()
}

// buildDirTar constructs an in-memory tar containing directory entries for
// fullPath and all of its ancestor directories.
func buildDirTar(fullPath string, mode int64) []byte {
	cleaned := strings.TrimPrefix(path.Clean(fullPath), "/")
	if mode <= 0 {
		mode = 0o755
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if cleaned == "" || cleaned == "." {
		_ = tw.Close()
		return buf.Bytes()
	}
	segments := strings.Split(cleaned, "/")
	for i := 1; i <= len(segments); i++ {
		dirName := strings.Join(segments[:i], "/") + "/"
		m := int64(0o755)
		if i == len(segments) {
			m = mode
		}
		_ = tw.WriteHeader(&tar.Header{
			Name:     dirName,
			Mode:     m,
			Typeflag: tar.TypeDir,
			Uid:      serviceUid,
			Gid:      serviceGid,
		})
	}
	_ = tw.Close()
	return buf.Bytes()
}

// StreamSingleFileTar writes a streaming tar archive containing parent
// directory headers and a single regular file entry whose body is copied from r
// (of known size). Used by the HTTP binary upload endpoint to avoid buffering
// large binaries twice in memory.
func StreamSingleFileTar(w io.Writer, fullPath string, size int64, mode int64, r io.Reader) error {
	cleaned := strings.TrimPrefix(path.Clean(fullPath), "/")
	if cleaned == "" || cleaned == "." {
		return fmt.Errorf("invalid file path %q", fullPath)
	}
	if mode <= 0 {
		mode = 0o644
	}
	tw := tar.NewWriter(w)
	segments := strings.Split(cleaned, "/")
	for i := 1; i < len(segments); i++ {
		dirName := strings.Join(segments[:i], "/") + "/"
		if err := tw.WriteHeader(&tar.Header{
			Name:     dirName,
			Mode:     0o755,
			Typeflag: tar.TypeDir,
			Uid:      serviceUid,
			Gid:      serviceGid,
		}); err != nil {
			return err
		}
	}
	if err := tw.WriteHeader(&tar.Header{
		Name:     cleaned,
		Mode:     mode,
		Size:     size,
		Typeflag: tar.TypeReg,
		Uid:      serviceUid,
		Gid:      serviceGid,
	}); err != nil {
		return err
	}
	if _, err := io.CopyN(tw, r, size); err != nil {
		return err
	}
	return tw.Close()
}

// detectMimeType infers the MIME type of a file from its extension and content.
func detectMimeType(filePath string, data []byte) string {
	if ext := path.Ext(filePath); ext != "" {
		if m := mime.TypeByExtension(ext); m != "" {
			// Strip "; charset=..." for cleaner MCP mimeType values.
			if idx := strings.IndexByte(m, ';'); idx >= 0 {
				m = strings.TrimSpace(m[:idx])
			}
			return m
		}
	}
	if len(data) > 0 {
		m := http.DetectContentType(data)
		if idx := strings.IndexByte(m, ';'); idx >= 0 {
			m = strings.TrimSpace(m[:idx])
		}
		return m
	}
	return "application/octet-stream"
}

func isInlineImageMime(mimeType string) bool {
	switch mimeType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func looksBinary(data []byte) bool {
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample)
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// --- stat_file ---

type statArgs struct {
	Path string `json:"path"`
}

func handleStatFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p statArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	cleaned := path.Clean(p.Path)
	st, err := dc.ContainerFileStat(ctx, id, cleaned)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "no such") || strings.Contains(lower, "not found") {
			return jsonTextResult(map[string]any{
				"path":   cleaned,
				"exists": false,
			})
		}
		return nil, err
	}
	return jsonTextResult(map[string]any{
		"path":       cleaned,
		"exists":     true,
		"name":       st.Name,
		"isDir":      st.Mode.IsDir(),
		"size":       st.Size,
		"mode":       st.Mode.String(),
		"modTime":    st.Mtime,
		"linkTarget": st.LinkTarget,
	})
}

// --- mkdir ---

type mkdirArgs struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

func handleMkdir(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p mkdirArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	cleaned := path.Clean(p.Path)
	if cleaned == "/" || cleaned == "." {
		return errorResult("cannot create root directory"), nil
	}
	mode, err := ParseFileMode(p.Mode, 0o755)
	if err != nil {
		return errorResult(err.Error()), nil
	}
	tarBytes := buildDirTar(cleaned, mode)
	if err := dc.ContainerFileUpload(ctx, id, "/", bytes.NewReader(tarBytes)); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("created directory %s (mode %04o)", cleaned, mode)), nil
}

// --- delete_file ---

type deleteArgs struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive"`
}

var protectedDeletePaths = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true,
	"/home": true, "/lib": true, "/lib64": true, "/proc": true, "/root": true,
	"/run": true, "/sbin": true, "/sys": true, "/usr": true, "/var": true,
}

func handleDeleteFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p deleteArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	cleaned := path.Clean(p.Path)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	if protectedDeletePaths[cleaned] {
		return errorResult(fmt.Sprintf("refusing to delete protected path %q", cleaned)), nil
	}
	flag := "-f"
	if p.Recursive {
		flag = "-rf"
	}
	cmd := fmt.Sprintf("rm %s -- %s", flag, shellquote.Join(cleaned))
	if _, err := dc.Exec(ctx, id, []string{"/bin/sh", "-c", cmd}, "", nil); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("deleted %s", cleaned)), nil
}

// --- move_file ---

type moveArgs struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

func handleMoveFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p moveArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Source) == "" || strings.TrimSpace(p.Destination) == "" {
		return errorResult("source and destination are required"), nil
	}
	src := path.Clean(p.Source)
	dst := path.Clean(p.Destination)
	if src == "/" || dst == "/" {
		return errorResult("cannot move root directory"), nil
	}
	dstParent := path.Dir(dst)
	cmd := fmt.Sprintf("mkdir -p -- %s && mv -- %s %s",
		shellquote.Join(dstParent), shellquote.Join(src), shellquote.Join(dst))
	if _, err := dc.Exec(ctx, id, []string{"/bin/sh", "-c", cmd}, "", nil); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("moved %s to %s", src, dst)), nil
}

// --- directory_tree ---

type treeArgs struct {
	Path       string   `json:"path"`
	MaxDepth   int      `json:"maxDepth"`
	MaxEntries int      `json:"maxEntries"`
	Exclude    []string `json:"exclude"`
}

type treeNode struct {
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size,omitempty"`
}

func handleDirectoryTree(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p treeArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	root := strings.TrimSpace(p.Path)
	if root == "" {
		root = "/"
	}
	root = path.Clean(root)
	maxDepth := p.MaxDepth
	if maxDepth <= 0 {
		maxDepth = defaultTreeDepth
	}
	if maxDepth > maxTreeDepth {
		maxDepth = maxTreeDepth
	}
	maxEntries := p.MaxEntries
	if maxEntries <= 0 {
		maxEntries = defaultTreeEntries
	}
	if maxEntries > maxTreeEntries {
		maxEntries = maxTreeEntries
	}
	excludeSet := map[string]bool{".git": true, "node_modules": true, "__pycache__": true}
	if p.Exclude != nil {
		excludeSet = make(map[string]bool, len(p.Exclude))
		for _, e := range p.Exclude {
			if e = strings.TrimSpace(e); e != "" {
				excludeSet[e] = true
			}
		}
	}

	rc, stat, err := dc.ContainerFileDownload(ctx, id, root)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if !stat.Mode.IsDir() {
		return errorResult("path is not a directory"), nil
	}

	nodes, truncated := walkArchiveTree(rc, root, stat.Name, maxDepth, maxEntries, excludeSet)
	return jsonTextResult(map[string]any{
		"root":      root,
		"maxDepth":  maxDepth,
		"count":     len(nodes),
		"truncated": truncated,
		"entries":   nodes,
	})
}

func walkArchiveTree(rc io.Reader, root, statName string, maxDepth, maxEntries int, exclude map[string]bool) ([]treeNode, bool) {
	tr := tar.NewReader(rc)
	rootPrefix := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(statName, "./"), "/"), "/")
	var nodes []treeNode
	truncated := false
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeDir {
			continue
		}
		name := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(hdr.Name, "./"), "/"), "/")
		if name == "" || name == "." || name == rootPrefix {
			continue
		}
		rel := name
		if rootPrefix != "" && strings.HasPrefix(name, rootPrefix+"/") {
			rel = strings.TrimPrefix(name, rootPrefix+"/")
		}
		if rel == "" {
			continue
		}
		parts := strings.Split(rel, "/")
		if len(parts) > maxDepth {
			continue
		}
		skip := false
		for _, seg := range parts {
			if exclude[seg] {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		if len(nodes) >= maxEntries {
			truncated = true
			break
		}
		fullPath := path.Join(root, rel)
		nodes = append(nodes, treeNode{
			Path:  fullPath,
			IsDir: hdr.Typeflag == tar.TypeDir,
			Size:  hdr.Size,
		})
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Path < nodes[j].Path })
	return nodes, truncated
}

// --- glob ---

type globArgs struct {
	Path       string `json:"path"`
	Pattern    string `json:"pattern"`
	MaxResults int    `json:"maxResults"`
}

func handleGlob(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p globArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	root := strings.TrimSpace(p.Path)
	if root == "" {
		root = "/"
	}
	root = path.Clean(root)
	pattern := strings.TrimSpace(p.Pattern)
	if pattern == "" {
		pattern = "*"
	}
	limit := p.MaxResults
	if limit <= 0 {
		limit = defaultGlobResults
	}
	if limit > maxGlobResults {
		limit = maxGlobResults
	}

	rc, stat, err := dc.ContainerFileDownload(ctx, id, root)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if !stat.Mode.IsDir() {
		if matchGlobPattern(pattern, stat.Name) {
			return jsonTextResult([]string{root})
		}
		return jsonTextResult([]string{})
	}

	matches := walkArchiveNamesCapped(rc, root, stat.Name, limit, func(relPath string) bool {
		return matchGlobPattern(pattern, relPath)
	})
	return jsonTextResult(matches)
}

// matchGlobPattern matches a relative path against pattern. If pattern contains
// no "/", it matches against the basename (standard find -name behavior). If it
// contains "/" or "**", it matches against the full relative path.
func matchGlobPattern(pattern, relPath string) bool {
	if !strings.Contains(pattern, "/") {
		matched, _ := path.Match(pattern, path.Base(relPath))
		return matched
	}
	if strings.Contains(pattern, "**") {
		reStr := "^" + globToRegex(pattern) + "$"
		re, err := regexp.Compile(reStr)
		if err != nil {
			return false
		}
		return re.MatchString(relPath)
	}
	matched, _ := path.Match(pattern, relPath)
	return matched
}

func globToRegex(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		if i+1 < len(pattern) && pattern[i] == '*' && pattern[i+1] == '*' {
			if i+2 < len(pattern) && pattern[i+2] == '/' {
				b.WriteString("(?:.*/)?")
				i += 2
			} else {
				b.WriteString(".*")
				i++
			}
			continue
		}
		switch pattern[i] {
		case '*':
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '.', '+', '(', ')', '|', '^', '$', '[', ']', '{', '}', '\\':
			b.WriteByte('\\')
			b.WriteByte(pattern[i])
		default:
			b.WriteByte(pattern[i])
		}
	}
	return b.String()
}

// walkArchiveNamesCapped reads a tar stream from rc and returns up to limit
// matching container paths, stopping early once the cap is reached.
func walkArchiveNamesCapped(rc io.Reader, root, statName string, limit int, keep func(relPath string) bool) []string {
	tr := tar.NewReader(rc)
	rootPrefix := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(statName, "./"), "/"), "/")
	var out []string
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeDir {
			continue
		}
		name := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(hdr.Name, "./"), "/"), "/")
		if name == "" || name == "." || name == rootPrefix {
			continue
		}
		rel := name
		if rootPrefix != "" && strings.HasPrefix(name, rootPrefix+"/") {
			rel = strings.TrimPrefix(name, rootPrefix+"/")
		}
		if keep(rel) {
			out = append(out, path.Join(root, rel))
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// --- search_files ---

type searchArgs struct {
	Path            string `json:"path"`
	Pattern         string `json:"pattern"`
	Include         string `json:"include"`
	CaseInsensitive bool   `json:"caseInsensitive"`
	Regex           bool   `json:"regex"`
	ContextLines    int    `json:"contextLines"`
	MaxResults      int    `json:"maxResults"`
}

// searchHit is one matched line from search_files.
type searchHit struct {
	Path    string   `json:"path"`
	Line    int      `json:"line"`
	Content string   `json:"content"`
	Before  []string `json:"before,omitempty"`
	After   []string `json:"after,omitempty"`
}

func handleSearchFiles(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p searchArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	root := strings.TrimSpace(p.Path)
	if root == "" {
		root = "/"
	}
	root = path.Clean(root)
	pattern := strings.TrimSpace(p.Pattern)
	if pattern == "" {
		return errorResult("pattern is required"), nil
	}
	var re *regexp.Regexp
	if p.Regex {
		expr := pattern
		if p.CaseInsensitive {
			expr = "(?i)" + expr
		}
		var err error
		re, err = regexp.Compile(expr)
		if err != nil {
			return errorResult("invalid regex pattern: " + err.Error()), nil
		}
	}
	needle := pattern
	if p.CaseInsensitive {
		needle = strings.ToLower(pattern)
	}
	include := strings.TrimSpace(p.Include)
	ctxLines := p.ContextLines
	if ctxLines < 0 {
		ctxLines = 0
	}
	if ctxLines > 5 {
		ctxLines = 5
	}
	limit := p.MaxResults
	if limit <= 0 {
		limit = defaultSearchResults
	}
	if limit > maxSearchResults {
		limit = maxSearchResults
	}

	rc, stat, err := dc.ContainerFileDownload(ctx, id, root)
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	var hits []searchHit
	if !stat.Mode.IsDir() {
		if include != "" {
			if matched, _ := path.Match(include, stat.Name); !matched {
				return jsonTextResult([]searchHit{})
			}
		}
		body, readErr := readArchiveFile(rc, stat.Name, maxSearchFileBytes)
		if readErr != nil {
			return nil, readErr
		}
		if !looksBinary(body) {
			hits = searchLinesAdv(root, string(body), needle, re, p.CaseInsensitive, ctxLines, limit)
		}
	} else {
		hits, err = searchArchive(rc, root, stat.Name, needle, re, p.CaseInsensitive, include, ctxLines, limit)
		if err != nil {
			return nil, err
		}
	}
	if hits == nil {
		hits = []searchHit{}
	}
	return jsonTextResult(hits)
}

func searchArchive(rc io.Reader, root, statName, needle string, re *regexp.Regexp, caseInsensitive bool, include string, ctxLines, limit int) ([]searchHit, error) {
	tr := tar.NewReader(rc)
	rootPrefix := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(statName, "./"), "/"), "/")
	var all []searchHit
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(hdr.Name, "./"), "/")
		rel := name
		if rootPrefix != "" && strings.HasPrefix(name, rootPrefix+"/") {
			rel = strings.TrimPrefix(name, rootPrefix+"/")
		}
		base := path.Base(strings.TrimSuffix(rel, "/"))
		if include != "" {
			if matched, _ := path.Match(include, base); !matched {
				continue
			}
		}
		if hdr.Size > maxSearchFileBytes {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(tr, maxSearchFileBytes+1))
		if err != nil || looksBinary(body) {
			continue
		}
		filePath := path.Join(root, rel)
		rem := limit - len(all)
		all = append(all, searchLinesAdv(filePath, string(body), needle, re, caseInsensitive, ctxLines, rem)...)
		if len(all) >= limit {
			break
		}
	}
	return all, nil
}

// searchLines returns every line in content that contains needle. Kept as a
// direct helper for substring matching and unit tests.
func searchLines(filePath, content, needle string, caseInsensitive bool) []searchHit {
	if needle == "" {
		return nil
	}
	if caseInsensitive {
		needle = strings.ToLower(needle)
	}
	return searchLinesAdv(filePath, content, needle, nil, caseInsensitive, 0, maxSearchResults)
}

func searchLinesAdv(filePath, content, needle string, re *regexp.Regexp, caseInsensitive bool, ctxLines, limit int) []searchHit {
	if re == nil && needle == "" {
		return nil
	}
	rawLines := strings.Split(content, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	for i := range rawLines {
		rawLines[i] = strings.TrimRight(rawLines[i], "\r")
	}
	var hits []searchHit
	for i, line := range rawLines {
		var matched bool
		if re != nil {
			matched = re.MatchString(line)
		} else {
			probe := line
			if caseInsensitive {
				probe = strings.ToLower(line)
			}
			matched = strings.Contains(probe, needle)
		}
		if !matched {
			continue
		}
		hit := searchHit{Path: filePath, Line: i + 1, Content: line}
		if ctxLines > 0 {
			lo := i - ctxLines
			if lo < 0 {
				lo = 0
			}
			if lo < i {
				hit.Before = append([]string(nil), rawLines[lo:i]...)
			}
			hi := i + 1 + ctxLines
			if hi > len(rawLines) {
				hi = len(rawLines)
			}
			if i+1 < hi {
				hit.After = append([]string(nil), rawLines[i+1:hi]...)
			}
		}
		hits = append(hits, hit)
		if limit > 0 && len(hits) >= limit {
			break
		}
	}
	return hits
}

// --- copy_file ---

type copyArgs struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

func handleCopyFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p copyArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Source) == "" || strings.TrimSpace(p.Destination) == "" {
		return errorResult("source and destination are required"), nil
	}
	p.Source = path.Clean(p.Source)
	p.Destination = path.Clean(p.Destination)

	rc, stat, err := dc.ContainerFileDownload(ctx, id, p.Source)
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	destBase := path.Base(p.Destination)
	if dstat, derr := dc.ContainerFileStat(ctx, id, p.Destination); derr == nil && dstat.Mode.IsDir() {
		destBase = path.Base(p.Source)
		p.Destination = path.Join(p.Destination, destBase)
	}
	rewritten, err := rewriteArchive(rc, stat.Name, destBase)
	if err != nil {
		return nil, err
	}

	destDir := path.Dir(p.Destination)
	if err := dc.ContainerFileUpload(ctx, id, destDir, bytes.NewReader(rewritten)); err != nil {
		return nil, err
	}
	return textResult(fmt.Sprintf("copied %s to %s", p.Source, p.Destination)), nil
}

// rewriteArchive reads a tar stream whose root entry is srcName and produces a
// new in-memory tar where that root is renamed to destName, preserving the
// relative structure beneath it. Symlinks/hardlinks are dropped for safety.
func rewriteArchive(rc io.Reader, srcName, destName string) ([]byte, error) {
	srcPrefix := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(srcName, "./"), "/"), "/")
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	tr := tar.NewReader(rc)
	for {
		hdr, err := tr.Next()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(hdr.Name, "./"), "/")
		rel := name
		if srcPrefix != "" && strings.HasPrefix(name, srcPrefix+"/") {
			rel = strings.TrimPrefix(name, srcPrefix+"/")
		} else if name == srcPrefix {
			rel = ""
		}
		newName := destName
		if rel != "" {
			newName = destName + "/" + rel
		}
		nh := *hdr
		nh.Name = newName
		nh.Uid = serviceUid
		nh.Gid = serviceGid
		if hdr.Typeflag == tar.TypeDir {
			nh.Name = strings.TrimSuffix(newName, "/") + "/"
		}
		if err := tw.WriteHeader(&nh); err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg && hdr.Size > 0 {
			if _, err := io.Copy(tw, io.LimitReader(tr, hdr.Size)); err != nil {
				return nil, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// --- upload_file (binary, base64-encoded, with chunked append, mode & sha256) ---

type uploadArgs struct {
	Path          string `json:"path"`
	ContentBase64 string `json:"content_base64"`
	Mode          string `json:"mode"`
	Append        bool   `json:"append"`
	SHA256        string `json:"sha256"`
}

func handleUploadFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p uploadArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	if strings.TrimSpace(p.ContentBase64) == "" {
		return errorResult("content_base64 is required"), nil
	}
	p.Path = path.Clean(p.Path)

	mode, err := ParseFileMode(p.Mode, 0o644)
	if err != nil {
		return errorResult(err.Error()), nil
	}

	// Strip optional whitespace/newlines inside base64 payload.
	cleanB64 := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, p.ContentBase64)

	dec := base64.StdEncoding
	decodedLen := dec.DecodedLen(len(cleanB64))
	if decodedLen > maxBinaryFileBytes {
		return errorResult(fmt.Sprintf("decoded file is %d bytes, exceeds %d byte limit per call (use append=true for chunked uploads or PUT /mcp/{token}/files for large binaries)", decodedLen, maxBinaryFileBytes)), nil
	}
	chunk := make([]byte, decodedLen)
	n, err := dec.Decode(chunk, []byte(cleanB64))
	if err != nil {
		return errorResult("invalid base64 content: " + err.Error()), nil
	}
	chunk = chunk[:n]

	finalData := chunk
	if p.Append {
		// Read existing file (if present) and append this chunk.
		if rc, stat, dlErr := dc.ContainerFileDownload(ctx, id, p.Path); dlErr == nil {
			defer rc.Close()
			if stat.Mode.IsDir() {
				return errorResult("path is a directory; cannot append to a directory"), nil
			}
			existing, readErr := readArchiveFile(rc, stat.Name, maxChunkedBinaryBytes)
			if readErr != nil {
				return errorResult("read existing file for append: " + readErr.Error()), nil
			}
			if len(existing)+len(chunk) > maxChunkedBinaryBytes {
				return errorResult(fmt.Sprintf("combined size %d exceeds %d byte chunked upload limit; use PUT /mcp/{token}/files for larger files", len(existing)+len(chunk), maxChunkedBinaryBytes)), nil
			}
			finalData = make([]byte, len(existing)+len(chunk))
			copy(finalData, existing)
			copy(finalData[len(existing):], chunk)
		}
	}

	sumHex := sha256HexBytes(finalData)
	if expected := strings.ToLower(strings.TrimSpace(p.SHA256)); expected != "" {
		// Accept matching either the final assembled file or this chunk.
		chunkSum := sha256HexBytes(chunk)
		if expected != sumHex && expected != chunkSum {
			return errorResult(fmt.Sprintf("sha256 mismatch: expected %s, got file=%s (chunk=%s)", expected, sumHex, chunkSum)), nil
		}
	}

	tarBytes := BuildPathTarWithMode(p.Path, finalData, mode)
	if err := dc.ContainerFileUpload(ctx, id, "/", bytes.NewReader(tarBytes)); err != nil {
		return nil, err
	}
	return jsonTextResult(map[string]any{
		"path":         p.Path,
		"bytesWritten": len(chunk),
		"totalSize":    len(finalData),
		"mode":         fmt.Sprintf("%04o", mode),
		"sha256":       sumHex,
	})
}

// --- download_file (binary, base64 + range chunking + MIME/SHA256 + native image block) ---

type downloadArgs struct {
	Path    string `json:"path"`
	Offset  int64  `json:"offset"`
	Length  int    `json:"length"`
	AsImage *bool  `json:"asImage"`
}

func handleDownloadFile(ctx context.Context, dc *dockerx.Client, id string, raw json.RawMessage) (*CallResult, error) {
	var p downloadArgs
	if err := parseArgs(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if strings.TrimSpace(p.Path) == "" {
		return errorResult("path is required"), nil
	}
	if p.Offset < 0 {
		return errorResult("offset must be >= 0"), nil
	}
	p.Path = path.Clean(p.Path)

	chunkLen := p.Length
	if chunkLen <= 0 || chunkLen > maxBinaryFileBytes {
		chunkLen = maxBinaryFileBytes
	}

	rc, stat, err := dc.ContainerFileDownload(ctx, id, p.Path)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if stat.Mode.IsDir() {
		return errorResult("path is a directory; download_file only handles single files (use GET /mcp/{token}/files?path=...&archive=tar for directories)"), nil
	}

	slice, totalSize, err := readArchiveFileRange(rc, stat.Name, p.Offset, chunkLen)
	if err != nil {
		return nil, err
	}
	eof := p.Offset+int64(len(slice)) >= totalSize
	mimeType := detectMimeType(p.Path, slice)
	sumHex := sha256HexBytes(slice)
	encoded := base64.StdEncoding.EncodeToString(slice)

	asImage := true
	if p.AsImage != nil {
		asImage = *p.AsImage
	}

	// For complete, reasonably-sized images, return a native MCP image content
	// block alongside metadata so multimodal agents can directly inspect the
	// image without parsing raw base64 out of JSON text.
	if asImage && p.Offset == 0 && eof && isInlineImageMime(mimeType) && len(slice) <= maxInlineImageBytes {
		metaJSON, _ := json.MarshalIndent(map[string]any{
			"path":      p.Path,
			"size":      len(slice),
			"totalSize": totalSize,
			"offset":    p.Offset,
			"length":    len(slice),
			"eof":       eof,
			"mimeType":  mimeType,
			"sha256":    sumHex,
			"base64":    encoded,
		}, "", "  ")
		return &CallResult{
			Content: []Content{
				{Type: "text", Text: string(metaJSON)},
				{Type: "image", Data: encoded, MimeType: mimeType},
			},
		}, nil
	}

	return jsonTextResult(map[string]any{
		"path":      p.Path,
		"size":      len(slice),
		"totalSize": totalSize,
		"offset":    p.Offset,
		"length":    len(slice),
		"eof":       eof,
		"mimeType":  mimeType,
		"sha256":    sumHex,
		"base64":    encoded,
	})
}

// readArchiveFile reads the first regular-file entry named name from a tar
// stream (as returned by CopyFromContainer for a single file), capped at limit
// bytes.
func readArchiveFile(rc io.Reader, name string, limit int) ([]byte, error) {
	tr := tar.NewReader(rc)
	for {
		hdr, err := tr.Next()
		if err != nil {
			if err == io.EOF {
				return nil, fmt.Errorf("file %q not found in archive", name)
			}
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if hdr.Size > int64(limit) {
			return nil, fmt.Errorf("file is %d bytes, exceeds %d byte limit", hdr.Size, limit)
		}
		return io.ReadAll(io.LimitReader(tr, int64(limit)+1))
	}
}

// readArchiveFileRange reads up to length bytes starting at offset from the
// first regular-file entry in a tar stream, returning the slice and the total
// file size. This enables chunked binary downloads of arbitrarily large files
// without loading the entire file into memory.
func readArchiveFileRange(rc io.Reader, name string, offset int64, length int) ([]byte, int64, error) {
	tr := tar.NewReader(rc)
	for {
		hdr, err := tr.Next()
		if err != nil {
			if err == io.EOF {
				return nil, 0, fmt.Errorf("file %q not found in archive", name)
			}
			return nil, 0, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if offset >= hdr.Size {
			return []byte{}, hdr.Size, nil
		}
		if offset > 0 {
			if _, err := io.CopyN(io.Discard, tr, offset); err != nil {
				return nil, hdr.Size, err
			}
		}
		data, err := io.ReadAll(io.LimitReader(tr, int64(length)))
		if err != nil {
			return nil, hdr.Size, err
		}
		return data, hdr.Size, nil
	}
}
