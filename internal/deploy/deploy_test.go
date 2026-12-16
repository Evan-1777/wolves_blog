package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type composeSpec struct {
	Services map[string]struct {
		Image       string            `yaml:"image"`
		Build       any               `yaml:"build"`
		Ports       []string          `yaml:"ports"`
		Volumes     []string          `yaml:"volumes"`
		Environment map[string]string `yaml:"environment"`
	} `yaml:"services"`
}

func TestDeployDefinitionsStaticAssertions(t *testing.T) {
	root := filepath.Join("..", "..")

	composeBytes, err := os.ReadFile(filepath.Join(root, "compose.yaml"))
	if err != nil {
		t.Fatalf("read compose.yaml: %v", err)
	}
	var spec composeSpec
	if err := yaml.Unmarshal(composeBytes, &spec); err != nil {
		t.Fatalf("parse compose.yaml: %v", err)
	}
	if len(spec.Services) != 1 {
		t.Fatalf("expected exactly 1 service (no bundled DB or proxy), got %d", len(spec.Services))
	}
	svc, ok := spec.Services["wolves_blog"]
	if !ok {
		t.Fatalf("missing wolves_blog service")
	}
	if svc.Build != nil {
		t.Fatalf("compose.yaml must pull image, not declare build")
	}
	if !strings.HasPrefix(svc.Image, "ghcr.io/evan-1777/wolves_blog") {
		t.Fatalf("unexpected image: %q", svc.Image)
	}
	if len(svc.Ports) != 1 || svc.Ports[0] != "127.0.0.1:8080:8080" {
		t.Fatalf("expected loopback-only 127.0.0.1:8080:8080 port, got %+v", svc.Ports)
	}
	if len(svc.Volumes) != 1 || svc.Volumes[0] != "./data:/data" {
		t.Fatalf("expected single ./data:/data mount, got %+v", svc.Volumes)
	}

	dockerBytes, err := os.ReadFile(filepath.Join(root, "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	dockerStr := string(dockerBytes)
	if !strings.Contains(dockerStr, "AS web-builder") || !strings.Contains(dockerStr, "AS go-builder") || !strings.Contains(dockerStr, "USER wolves") {
		t.Fatalf("Dockerfile missing multi-stage or non-root USER")
	}

	envBytes, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	envStr := string(envBytes)
	for _, requiredKey := range []string{"SITE_URL=", "LOGIN_PATH=", "ADMIN_USER=", "ADMIN_PASS="} {
		if !strings.Contains(envStr, requiredKey) {
			t.Fatalf(".env.example missing %s", requiredKey)
		}
	}
	if strings.Contains(envStr, "ghp_") || strings.Contains(envStr, "github_pat_") {
		t.Fatalf(".env.example contains suspicious token prefix")
	}
}
