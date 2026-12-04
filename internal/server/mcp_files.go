package server

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"mudp/internal/mcp"
)

// mcpHTTPMaxFileBytes caps direct HTTP binary uploads via /mcp/{token}/files.
// Unlike JSON-RPC base64 tool calls (capped at 16 MiB/chunk), this endpoint
// streams through a temp file and tar pipe so large binaries (models, archives,
// firmware, datasets) do not inflate server memory.
const mcpHTTPMaxFileBytes = 512 << 20 // 512 MiB

// mcpFileDownload streams a file (or tar archive of a directory) directly out
// of the token's container without base64 overhead.
//
// GET /mcp/{token}/files?path=/abs/path[&archive=tar]
func (a *App) mcpFileDownload(w http.ResponseWriter, r *http.Request) {
	tok, ok := a.resolveMcpContainer(w, r)
	if !ok {
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeErr(w, http.StatusBadRequest, "path query parameter is required")
		return
	}
	filePath := path.Clean(rawPath)
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}

	rc, stat, err := a.docker.ContainerFileDownload(r.Context(), tok.ContainerID, filePath)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer rc.Close()

	auditArgs, _ := json.Marshal(map[string]any{"path": filePath})
	a.mcpAuditHook(tok)("http.download_file", auditArgs)

	wantTar := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("archive")), "tar")
	if stat.Mode.IsDir() || wantTar {
		base := path.Base(filePath)
		if base == "" || base == "/" || base == "." {
			base = tok.ContainerName
			if base == "" {
				base = "container"
			}
		}
		w.Header().Set("Content-Type", "application/x-tar")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": base + ".tar"}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rc)
		return
	}

	tr := tar.NewReader(rc)
	var hdr *tar.Header
	for {
		h, err := tr.Next()
		if err != nil {
			writeErr(w, http.StatusNotFound, "file not found in container archive")
			return
		}
		if h.Typeflag == tar.TypeReg {
			hdr = h
			break
		}
	}

	// Sniff up to 512 bytes for Content-Type if extension does not resolve.
	var sniff [512]byte
	n, readErr := io.ReadFull(tr, sniff[:])
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		writeErr(w, http.StatusInternalServerError, readErr.Error())
		return
	}
	contentType := mime.TypeByExtension(path.Ext(filePath))
	if contentType == "" {
		contentType = http.DetectContentType(sniff[:n])
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(hdr.Size, 10))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(filePath)}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if n > 0 {
		_, _ = w.Write(sniff[:n])
	}
	_, _ = io.Copy(w, tr)
}

// mcpFileUpload writes a raw binary body or multipart/form-data file directly
// into the token's container without base64 overhead. Parent directories are
// created automatically and file ownership is stamped with the mudp service
// uid/gid.
//
// PUT|POST /mcp/{token}/files?path=/abs/path[&mode=0755][&sha256=<hex>]
func (a *App) mcpFileUpload(w http.ResponseWriter, r *http.Request) {
	tok, ok := a.resolveMcpContainer(w, r)
	if !ok {
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	mode, err := mcp.ParseFileMode(r.URL.Query().Get("mode"), 0o644)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	expectedSHA := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Content-SHA256")))
	if expectedSHA == "" {
		expectedSHA = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sha256")))
	}

	var src io.Reader = r.Body
	var uploadedFilename string
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(ct), "multipart/form-data") {
		mr, err := r.MultipartReader()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid multipart request: "+err.Error())
			return
		}
		var filePart io.Reader
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				writeErr(w, http.StatusBadRequest, "read multipart: "+err.Error())
				return
			}
			if part.FormName() == "file" {
				filePart = part
				uploadedFilename = path.Base(part.FileName())
				break
			}
			if part.FormName() == "path" && rawPath == "" {
				b, _ := io.ReadAll(io.LimitReader(part, 4096))
				rawPath = strings.TrimSpace(string(b))
			}
			_ = part.Close()
		}
		if filePart == nil {
			writeErr(w, http.StatusBadRequest, "multipart form field \"file\" is required")
			return
		}
		src = filePart
	}

	if rawPath == "" {
		writeErr(w, http.StatusBadRequest, "path query parameter is required")
		return
	}
	if strings.HasSuffix(rawPath, "/") && uploadedFilename != "" && uploadedFilename != "." && uploadedFilename != "/" {
		rawPath = rawPath + uploadedFilename
	}
	filePath := path.Clean(rawPath)
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}
	if filePath == "/" {
		writeErr(w, http.StatusBadRequest, "invalid file path")
		return
	}

	// Spool into a temp file so we know the exact byte size required for the
	// tar header and can verify SHA-256 before touching the container.
	tmp, err := os.CreateTemp("", "mudp-mcp-upload-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "temp file: "+err.Error())
		return
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(src, mcpHTTPMaxFileBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "read upload body: "+err.Error())
		return
	}
	if written > mcpHTTPMaxFileBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file exceeds %d byte limit", mcpHTTPMaxFileBytes))
		return
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if expectedSHA != "" && expectedSHA != actualSHA {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("sha256 mismatch: expected %s, got %s", expectedSHA, actualSHA))
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	pr, pw := io.Pipe()
	go func() {
		err := mcp.StreamSingleFileTar(pw, filePath, written, mode, tmp)
		_ = pw.CloseWithError(err)
	}()
	if err := a.docker.ContainerFileUpload(r.Context(), tok.ContainerID, "/", pr); err != nil {
		_ = pr.Close()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	auditArgs, _ := json.Marshal(map[string]any{"path": filePath, "size": written, "mode": fmt.Sprintf("%04o", mode)})
	a.mcpAuditHook(tok)("http.upload_file", auditArgs)

	writeJSON(w, http.StatusOK, map[string]any{
		"path":   filePath,
		"size":   written,
		"mode":   fmt.Sprintf("%04o", mode),
		"sha256": actualSHA,
	})
}
