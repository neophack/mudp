package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"mudp/internal/dockerx"
)

func containerResources() ([]Resource, []ResourceTemplate) {
	resources := []Resource{
		{
			URI:         "container://info",
			Name:        "Container Inspect Info",
			Description: "Container state, image, IP, ports, environment, labels, mounts, networks, and GPU configuration.",
			MimeType:    "application/json",
		},
		{
			URI:         "container://stats",
			Name:        "Container Resource Stats",
			Description: "One-shot CPU, memory, network, block I/O, PID, and GPU utilization snapshot.",
			MimeType:    "application/json",
		},
		{
			URI:         "container://logs",
			Name:        "Container Logs (tail 200)",
			Description: "Most recent 200 lines of container stdout and stderr logs.",
			MimeType:    "text/plain",
		},
	}
	templates := []ResourceTemplate{
		{
			URITemplate: "container://file/{path}",
			Name:        "Container File",
			Description: "Read a file inside the container by absolute path (returns text for UTF-8 files and base64 blob for binary files, up to 16 MiB).",
		},
	}
	return resources, templates
}

func containerResourceReader(dc *dockerx.Client, id string) ResourceReader {
	return func(ctx context.Context, uri string) ([]ResourceContent, error) {
		switch {
		case uri == "container://info":
			info, err := dc.Inspect(ctx, id)
			if err != nil {
				return nil, err
			}
			b, err := json.MarshalIndent(info, "", "  ")
			if err != nil {
				return nil, err
			}
			return []ResourceContent{{URI: uri, MimeType: "application/json", Text: string(b)}}, nil

		case uri == "container://stats":
			gpuSpec, _ := dc.ContainerLabel(ctx, id, "mudp.gpu")
			sample, err := dc.SampleStatsWithGPU(ctx, id, gpuSpec)
			if err != nil {
				return nil, err
			}
			b, err := json.MarshalIndent(sample, "", "  ")
			if err != nil {
				return nil, err
			}
			return []ResourceContent{{URI: uri, MimeType: "application/json", Text: string(b)}}, nil

		case uri == "container://logs":
			logs, err := dc.Logs(ctx, id, 200)
			if err != nil {
				return nil, err
			}
			return []ResourceContent{{URI: uri, MimeType: "text/plain", Text: logs}}, nil

		case strings.HasPrefix(uri, "container://file/"):
			filePath := strings.TrimPrefix(uri, "container://file")
			if !strings.HasPrefix(filePath, "/") {
				filePath = "/" + filePath
			}
			filePath = path.Clean(filePath)
			rc, stat, err := dc.ContainerFileDownload(ctx, id, filePath)
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			if stat.Mode.IsDir() {
				return nil, fmt.Errorf("path %q is a directory", filePath)
			}
			data, err := readArchiveFile(rc, stat.Name, maxBinaryFileBytes)
			if err != nil {
				return nil, err
			}
			mimeType := detectMimeType(filePath, data)
			if looksBinary(data) {
				return []ResourceContent{{
					URI:      uri,
					MimeType: mimeType,
					Blob:     base64.StdEncoding.EncodeToString(data),
				}}, nil
			}
			return []ResourceContent{{
				URI:      uri,
				MimeType: mimeType,
				Text:     string(data),
			}}, nil

		default:
			return nil, fmt.Errorf("unknown resource URI: %s", uri)
		}
	}
}
