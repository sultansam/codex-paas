package detection

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectDockerfile(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"Dockerfile": "FROM alpine\nEXPOSE 9000\n",
		"go.mod":     "module example\n",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "docker", "dockerfile", BuildStrategyDockerfile, 9000)
}

func TestDetectNext(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"package.json":      `{"scripts":{"build":"next build","start":"next start"},"dependencies":{"next":"16.0.0"}}`,
		"package-lock.json": "{}",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "node", "nextjs", BuildStrategyGeneratedNode, 3000)
	if result.PackageManager != "npm" {
		t.Fatalf("package manager = %q, want npm", result.PackageManager)
	}
}

func TestDetectVite(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"package.json":   `{"scripts":{"build":"vite build"},"devDependencies":{"vite":"5.0.0"}}`,
		"pnpm-lock.yaml": "",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "node", "vite", BuildStrategyGeneratedNode, 80)
	if result.PackageManager != "pnpm" {
		t.Fatalf("package manager = %q, want pnpm", result.PackageManager)
	}
}

func TestDetectExpress(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"package.json": `{"scripts":{"start":"node server.js"},"dependencies":{"express":"4.0.0"}}`,
		"server.js":    "require('express')()",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "node", "node", BuildStrategyGeneratedNode, 3000)
}

func TestDetectGo(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"go.mod":  "module example\n",
		"main.go": "package main\nfunc main(){}\n",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "go", "go", BuildStrategyGeneratedGo, 8080)
}

func TestDetectGoExampleWithoutDockerfile(t *testing.T) {
	sourceDir := filepath.Join("..", "..", "examples", "go-autodetect-app")

	result, err := Detect(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "go", "go", BuildStrategyGeneratedGo, 8080)
}

func TestDetectStatic(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"index.html": "<h1>Hello</h1>",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "static", "static", BuildStrategyGeneratedStatic, 80)
}

func TestDetectUnknown(t *testing.T) {
	dir := tempSource(t, map[string]string{
		"README.md": "unknown",
	})

	result, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, result, "unknown", "unknown", BuildStrategyManual, 8080)
}

func TestGenerateDockerfile(t *testing.T) {
	result := Result{
		Runtime:        "go",
		Framework:      "go",
		BuildStrategy:  BuildStrategyGeneratedGo,
		InternalPort:   8080,
		StartCommand:   "/app/server",
		BuildCommand:   "go build -o /out/server ./...",
		PackageManager: "",
	}

	dockerfile, err := GenerateDockerfile(result)
	if err != nil {
		t.Fatal(err)
	}
	if dockerfile == "" {
		t.Fatal("generated Dockerfile is empty")
	}
}

func tempSource(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func assertResult(t *testing.T, result Result, runtime, framework, strategy string, port int) {
	t.Helper()

	if result.Runtime != runtime {
		t.Fatalf("runtime = %q, want %q", result.Runtime, runtime)
	}
	if result.Framework != framework {
		t.Fatalf("framework = %q, want %q", result.Framework, framework)
	}
	if result.BuildStrategy != strategy {
		t.Fatalf("strategy = %q, want %q", result.BuildStrategy, strategy)
	}
	if result.InternalPort != port {
		t.Fatalf("port = %d, want %d", result.InternalPort, port)
	}
}
