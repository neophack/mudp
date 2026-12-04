package server

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/docker/api/types"
	"github.com/go-chi/chi/v5"

	"mudp/internal/dockerx"
	"mudp/internal/store"
)

type fakeMCPDocker struct {
	files map[string][]byte
}

func (f *fakeMCPDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/_ping") {
		w.Header().Set("Api-Version", "1.44")
		w.WriteHeader(http.StatusOK)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/json") {
		resp := map[string]any{
			"Id":   "cid-1",
			"Name": "/mudp-admin-box",
			"Config": map[string]any{
				"Labels": map[string]string{
					"mudp.managed": "true",
					"mudp.user":    "admin",
					"mudp.name":    "box",
				},
			},
			"State": map[string]any{"Running": true, "Status": "running"},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/archive") {
		http.NotFound(w, r)
		return
	}
	p := r.URL.Query().Get("path")
	body, ok := f.files[p]
	stat, _ := json.Marshal(types.ContainerPathStat{Name: path.Base(p), Mode: 0o644, Size: int64(len(body))})
	switch r.Method {
	case http.MethodHead:
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		_ = tw.WriteHeader(&tar.Header{Name: path.Base(p), Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(body)
		_ = tw.Close()
		_, _ = w.Write(buf.Bytes())
	case http.MethodPut:
		tr := tar.NewReader(r.Body)
		for {
			hdr, err := tr.Next()
			if err != nil {
				break
			}
			if hdr.Typeflag != tar.TypeReg {
				continue
			}
			data, _ := io.ReadAll(tr)
			f.files[path.Join("/", p, strings.TrimPrefix(hdr.Name, "./"))] = data
		}
		w.WriteHeader(http.StatusOK)
	}
}

func TestMCPHTTPBinaryUploadDownload(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate("admin", "test-admin-pw"); err != nil {
		t.Fatal(err)
	}
	admin, err := db.Authenticate("admin", "test-admin-pw")
	if err != nil {
		t.Fatal(err)
	}
	cleartext, hash, err := generateMCPToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateMCPToken(admin.ID, "cid-1", "box", "dev", hash, ""); err != nil {
		t.Fatal(err)
	}

	fake := &fakeMCPDocker{files: map[string][]byte{}}
	dockerSrv := httptest.NewServer(fake)
	defer dockerSrv.Close()
	dc, err := dockerx.NewWithHost("tcp://" + strings.TrimPrefix(dockerSrv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer dc.Close()

	app := &App{db: db, docker: dc}
	r := chi.NewRouter()
	r.Get("/mcp/{token}/files", app.mcpFileDownload)
	r.Put("/mcp/{token}/files", app.mcpFileUpload)
	r.Post("/mcp/{token}/files", app.mcpFileUpload)

	// 1. PUT raw binary with SHA-256 verification.
	payload := []byte{0x7f, 'E', 'L', 'F', 0x00, 0xFF, 0x01, 0x02, 0x03}
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	putReq := httptest.NewRequest(http.MethodPut, "/mcp/"+cleartext+"/files?path=/workspace/app.bin&mode=0755", bytes.NewReader(payload))
	putReq.Header.Set("X-Content-SHA256", sumHex)
	putRec := httptest.NewRecorder()
	r.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", putRec.Code, putRec.Body.String())
	}
	if !bytes.Equal(fake.files["/workspace/app.bin"], payload) {
		t.Fatalf("stored binary mismatch: got %x, want %x", fake.files["/workspace/app.bin"], payload)
	}

	// 2. GET raw binary back byte-identical.
	getReq := httptest.NewRequest(http.MethodGet, "/mcp/"+cleartext+"/files?path=/workspace/app.bin", nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", getRec.Code, getRec.Body.String())
	}
	if !bytes.Equal(getRec.Body.Bytes(), payload) {
		t.Fatalf("downloaded binary mismatch: got %x, want %x", getRec.Body.Bytes(), payload)
	}

	// 3. POST multipart/form-data upload into directory path ending with '/'.
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("file", "model.onnx")
	mpPayload := []byte{0x08, 0x09, 0x0A, 0x00, 0xFE}
	_, _ = fw.Write(mpPayload)
	_ = mw.Close()

	postReq := httptest.NewRequest(http.MethodPost, "/mcp/"+cleartext+"/files?path=/workspace/models/", &mp)
	postReq.Header.Set("Content-Type", mw.FormDataContentType())
	postRec := httptest.NewRecorder()
	r.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST multipart status = %d, body = %s", postRec.Code, postRec.Body.String())
	}
	if !bytes.Equal(fake.files["/workspace/models/model.onnx"], mpPayload) {
		t.Fatalf("multipart binary mismatch: got %x, want %x", fake.files["/workspace/models/model.onnx"], mpPayload)
	}

	// 4. Verify SHA-256 mismatch is rejected with 400.
	badReq := httptest.NewRequest(http.MethodPut, "/mcp/"+cleartext+"/files?path=/workspace/bad.bin", bytes.NewReader(payload))
	badReq.Header.Set("X-Content-SHA256", "deadbeef")
	badRec := httptest.NewRecorder()
	r.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad sha256 status = %d, want 400", badRec.Code)
	}
}
