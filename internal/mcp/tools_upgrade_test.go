package mcp

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"mudp/internal/dockerx"
)

func newFakeDockerClient(t *testing.T, initial map[string][]byte) (*dockerx.Client, *fakeDockerArchive) {
	t.Helper()
	if initial == nil {
		initial = map[string][]byte{}
	}
	fake := &fakeDockerArchive{files: initial}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dc, err := dockerx.NewWithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatalf("docker client: %v", err)
	}
	t.Cleanup(func() { _ = dc.Close() })
	return dc, fake
}

func TestUploadFile_ChunkedAppendModeAndSHA256(t *testing.T) {
	dc, fake := newFakeDockerClient(t, nil)
	ctx := context.Background()

	part1 := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	part2 := []byte{0xDE, 0xAD, 0xBE, 0xEF, 0xCA, 0xFE}
	full := append(append([]byte{}, part1...), part2...)

	// Upload chunk 1 with mode 0755 and chunk SHA-256 verification.
	args1, _ := json.Marshal(uploadArgs{
		Path:          "/usr/local/bin/tool",
		ContentBase64: base64.StdEncoding.EncodeToString(part1),
		Mode:          "0755",
		SHA256:        sha256HexBytes(part1),
	})
	res, err := handleUploadFile(ctx, dc, "c1", args1)
	if err != nil || res.IsError {
		t.Fatalf("chunk1 upload failed: err=%v isErr=%v body=%+v", err, res.IsError, res)
	}

	// Upload chunk 2 with append=true and final assembled SHA-256 verification.
	args2, _ := json.Marshal(uploadArgs{
		Path:          "/usr/local/bin/tool",
		ContentBase64: base64.StdEncoding.EncodeToString(part2),
		Mode:          "0755",
		Append:        true,
		SHA256:        sha256HexBytes(full),
	})
	res, err = handleUploadFile(ctx, dc, "c1", args2)
	if err != nil || res.IsError {
		t.Fatalf("chunk2 upload failed: err=%v isErr=%v body=%+v", err, res.IsError, res)
	}
	if !bytes.Equal(fake.files["/usr/local/bin/tool"], full) {
		t.Fatalf("assembled bytes mismatch: got %x, want %x", fake.files["/usr/local/bin/tool"], full)
	}

	// Bad SHA-256 must be rejected before overwriting.
	badArgs, _ := json.Marshal(uploadArgs{
		Path:          "/usr/local/bin/tool",
		ContentBase64: base64.StdEncoding.EncodeToString([]byte("corrupt")),
		SHA256:        "0000000000000000000000000000000000000000000000000000000000000000",
	})
	res, err = handleUploadFile(ctx, dc, "c1", badArgs)
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].Text, "sha256 mismatch") {
		t.Fatalf("expected sha256 mismatch error, got err=%v res=%+v", err, res)
	}
	if !bytes.Equal(fake.files["/usr/local/bin/tool"], full) {
		t.Fatal("failed sha256 upload must not overwrite existing file")
	}
}

func TestDownloadFile_ChunkedRangeAndNativeImage(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x01, 0x02, 0x03}
	dc, _ := newFakeDockerClient(t, map[string][]byte{
		"/tmp/pic.png": pngBytes,
	})
	ctx := context.Background()

	// Full download of PNG returns native MCP image block + metadata text block.
	args, _ := json.Marshal(downloadArgs{Path: "/tmp/pic.png"})
	res, err := handleDownloadFile(ctx, dc, "c1", args)
	if err != nil || res.IsError {
		t.Fatalf("full download: err=%v res=%+v", err, res)
	}
	if len(res.Content) != 2 {
		t.Fatalf("expected 2 content blocks (metadata text + image), got %d", len(res.Content))
	}
	if res.Content[0].Type != "text" {
		t.Errorf("first block = %+v, want text metadata", res.Content[0])
	}
	if res.Content[1].Type != "image" || res.Content[1].MimeType != "image/png" {
		t.Errorf("second block = %+v, want image/png", res.Content[1])
	}

	// Range download (offset=4, length=4) returns partial chunk with eof=false and single text block.
	args, _ = json.Marshal(downloadArgs{Path: "/tmp/pic.png", Offset: 4, Length: 4})
	res, err = handleDownloadFile(ctx, dc, "c1", args)
	if err != nil || res.IsError {
		t.Fatalf("range download: err=%v res=%+v", err, res)
	}
	if len(res.Content) != 1 || res.Content[0].Type != "text" {
		t.Fatalf("range download should return 1 text block, got %+v", res.Content)
	}
	var reply struct {
		TotalSize int64  `json:"totalSize"`
		Offset    int64  `json:"offset"`
		Length    int    `json:"length"`
		EOF       bool   `json:"eof"`
		SHA256    string `json:"sha256"`
		Base64    string `json:"base64"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &reply); err != nil {
		t.Fatalf("unmarshal range reply: %v", err)
	}
	got, _ := base64.StdEncoding.DecodeString(reply.Base64)
	if !bytes.Equal(got, pngBytes[4:8]) {
		t.Errorf("range slice = %x, want %x", got, pngBytes[4:8])
	}
	if reply.TotalSize != int64(len(pngBytes)) || reply.Offset != 4 || reply.Length != 4 || reply.EOF {
		t.Errorf("unexpected range metadata: %+v", reply)
	}
	if reply.SHA256 != sha256HexBytes(pngBytes[4:8]) {
		t.Errorf("sha256 = %s, want %s", reply.SHA256, sha256HexBytes(pngBytes[4:8]))
	}
}

func TestReadFile_LineRangeAndNumbers(t *testing.T) {
	dc, _ := newFakeDockerClient(t, map[string][]byte{
		"/tmp/a.txt": []byte("line1\nline2\nline3\nline4\n"),
	})
	args, _ := json.Marshal(readArgs{Path: "/tmp/a.txt", StartLine: 2, EndLine: 3, LineNumbers: true})
	res, err := handleReadFile(context.Background(), dc, "c1", args)
	if err != nil || res.IsError {
		t.Fatalf("read_file: err=%v res=%+v", err, res)
	}
	want := "2: line2\n3: line3"
	if res.Content[0].Text != want {
		t.Errorf("got %q, want %q", res.Content[0].Text, want)
	}
}

func TestStatFile_ExistsAndMissing(t *testing.T) {
	dc, _ := newFakeDockerClient(t, map[string][]byte{
		"/tmp/hello.txt": []byte("hello"),
	})
	ctx := context.Background()

	args, _ := json.Marshal(statArgs{Path: "/tmp/hello.txt"})
	res, err := handleStatFile(ctx, dc, "c1", args)
	if err != nil || res.IsError {
		t.Fatalf("stat existing: err=%v res=%+v", err, res)
	}
	if !strings.Contains(res.Content[0].Text, `"exists": true`) || !strings.Contains(res.Content[0].Text, `"size": 5`) {
		t.Errorf("unexpected stat output: %s", res.Content[0].Text)
	}

	args, _ = json.Marshal(statArgs{Path: "/tmp/nope.txt"})
	res, err = handleStatFile(ctx, dc, "c1", args)
	if err != nil || res.IsError {
		t.Fatalf("stat missing: err=%v res=%+v", err, res)
	}
	if !strings.Contains(res.Content[0].Text, `"exists": false`) {
		t.Errorf("expected exists=false, got %s", res.Content[0].Text)
	}
}

func TestDeleteFile_RefusesProtectedPaths(t *testing.T) {
	dc, _ := newFakeDockerClient(t, nil)
	for _, p := range []string{"/", "/etc", "/usr", "/bin"} {
		args, _ := json.Marshal(deleteArgs{Path: p, Recursive: true})
		res, err := handleDeleteFile(context.Background(), dc, "c1", args)
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].Text, "protected") {
			t.Errorf("delete %q should be refused, got err=%v res=%+v", p, err, res)
		}
	}
}

func TestGlobPattern_DoubleStar(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"*.go", "a/b/main.go", true},
		{"src/**/*.ts", "src/a/b/app.ts", true},
		{"src/**/*.ts", "src/app.ts", true},
		{"src/**/*.ts", "other/app.ts", false},
	}
	for _, tc := range cases {
		if got := matchGlobPattern(tc.pattern, tc.path); got != tc.want {
			t.Errorf("matchGlobPattern(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestWalkArchiveTree_DepthAndExclude(t *testing.T) {
	src := makeArchive([]struct {
		name     string
		typeflag byte
		body     string
	}{
		{"proj", tar.TypeDir, ""},
		{"proj/main.go", tar.TypeReg, "package main"},
		{"proj/.git", tar.TypeDir, ""},
		{"proj/.git/config", tar.TypeReg, "secret"},
		{"proj/a", tar.TypeDir, ""},
		{"proj/a/b", tar.TypeDir, ""},
		{"proj/a/b/deep.txt", tar.TypeReg, "too deep"},
	})
	nodes, truncated := walkArchiveTree(bytes.NewReader(src), "/proj", "proj", 2, 100, map[string]bool{".git": true})
	if truncated {
		t.Error("expected not truncated")
	}
	paths := map[string]bool{}
	for _, n := range nodes {
		paths[n.Path] = true
	}
	if !paths["/proj/main.go"] || !paths["/proj/a"] || !paths["/proj/a/b"] {
		t.Errorf("missing expected entries in %v", paths)
	}
	if paths["/proj/.git"] || paths["/proj/.git/config"] {
		t.Errorf("excluded .git leaked into tree: %v", paths)
	}
	if paths["/proj/a/b/deep.txt"] {
		t.Errorf("depth > 2 entry leaked into tree: %v", paths)
	}
}

func TestMCPResources_ListAndReadBinaryAndText(t *testing.T) {
	binData := []byte{0x00, 0x01, 0xFF, 0xFE}
	dc, _ := newFakeDockerClient(t, map[string][]byte{
		"/workspace/readme.txt": []byte("hello mcp"),
		"/workspace/raw.bin":    binData,
	})
	res, tpl := containerResources()
	srv := NewServer("test", "1.1.0", nil).WithResources(res, tpl, containerResourceReader(dc, "c1"))

	// initialize must advertise resources capability.
	initResp := call(t, srv, "initialize", map[string]any{})
	caps := initResp["result"].(map[string]any)["capabilities"].(map[string]any)
	if _, ok := caps["resources"]; !ok {
		t.Fatalf("initialize missing resources capability: %v", caps)
	}

	// resources/list
	listResp := call(t, srv, "resources/list", nil)
	items := listResp["result"].(map[string]any)["resources"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 static resources, got %d", len(items))
	}

	// resources/read text file
	readTxt := call(t, srv, "resources/read", map[string]any{"uri": "container://file/workspace/readme.txt"})
	contents := readTxt["result"].(map[string]any)["contents"].([]any)
	c0 := contents[0].(map[string]any)
	if c0["text"] != "hello mcp" {
		t.Errorf("text resource = %+v", c0)
	}

	// resources/read binary file -> blob
	readBin := call(t, srv, "resources/read", map[string]any{"uri": "container://file/workspace/raw.bin"})
	bContents := readBin["result"].(map[string]any)["contents"].([]any)
	b0 := bContents[0].(map[string]any)
	decoded, err := base64.StdEncoding.DecodeString(b0["blob"].(string))
	if err != nil || !bytes.Equal(decoded, binData) {
		t.Errorf("binary resource blob = %+v (err=%v)", b0, err)
	}
}
