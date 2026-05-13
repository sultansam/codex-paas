package detection

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	BuildStrategyDockerfile      = "dockerfile"
	BuildStrategyGeneratedNode   = "generated_node"
	BuildStrategyGeneratedGo     = "generated_go"
	BuildStrategyGeneratedStatic = "generated_static"
	BuildStrategyManual          = "manual_config_required"
)

type Result struct {
	Runtime         string         `json:"runtime"`
	Framework       string         `json:"framework"`
	PackageManager  string         `json:"package_manager,omitempty"`
	BuildStrategy   string         `json:"build_strategy"`
	InstallCommand  string         `json:"install_command,omitempty"`
	BuildCommand    string         `json:"build_command,omitempty"`
	StartCommand    string         `json:"start_command,omitempty"`
	OutputDirectory string         `json:"output_directory,omitempty"`
	InternalPort    int            `json:"internal_port"`
	HealthCheckPath string         `json:"health_check_path"`
	Confidence      int            `json:"confidence"`
	Reasons         []string       `json:"reasons"`
	Metadata        map[string]any `json:"metadata"`
}

type packageJSON struct {
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func Detect(sourceDir string) (Result, error) {
	info, err := os.Stat(sourceDir)
	if err != nil {
		return Result{}, err
	}
	if !info.IsDir() {
		return Result{}, fmt.Errorf("source path must be a directory")
	}

	if dockerfilePath := firstExisting(sourceDir, "Dockerfile", "dockerfile"); dockerfilePath != "" {
		return detectDockerfile(sourceDir, dockerfilePath), nil
	}

	if exists(sourceDir, "package.json") {
		return detectNode(sourceDir)
	}

	if exists(sourceDir, "go.mod") {
		return Result{
			Runtime:         "go",
			Framework:       "go",
			BuildStrategy:   BuildStrategyGeneratedGo,
			BuildCommand:    "go build -o /out/server ./...",
			StartCommand:    "/app/server",
			InternalPort:    8080,
			HealthCheckPath: "/healthz",
			Confidence:      86,
			Reasons:         []string{"Found go.mod"},
			Metadata:        map[string]any{"manifest": "go.mod"},
		}, nil
	}

	if exists(sourceDir, "index.html") {
		return Result{
			Runtime:         "static",
			Framework:       "static",
			BuildStrategy:   BuildStrategyGeneratedStatic,
			StartCommand:    "nginx -g 'daemon off;'",
			OutputDirectory: ".",
			InternalPort:    80,
			HealthCheckPath: "/",
			Confidence:      80,
			Reasons:         []string{"Found index.html"},
			Metadata:        map[string]any{"entrypoint": "index.html"},
		}, nil
	}

	return Result{
		Runtime:         "unknown",
		Framework:       "unknown",
		BuildStrategy:   BuildStrategyManual,
		InternalPort:    8080,
		HealthCheckPath: "/",
		Confidence:      10,
		Reasons:         []string{"No supported manifest or Dockerfile found"},
		Metadata:        map[string]any{},
	}, nil
}

func GenerateDockerfile(result Result) (string, error) {
	switch result.BuildStrategy {
	case BuildStrategyGeneratedNode:
		if result.Framework == "vite" {
			return generatedViteDockerfile(result), nil
		}
		return generatedNodeDockerfile(result), nil
	case BuildStrategyGeneratedGo:
		return generatedGoDockerfile(result), nil
	case BuildStrategyGeneratedStatic:
		return generatedStaticDockerfile(result), nil
	default:
		return "", fmt.Errorf("build strategy %q does not support generated Dockerfile", result.BuildStrategy)
	}
}

func detectDockerfile(sourceDir, dockerfilePath string) Result {
	port := exposedPort(dockerfilePath)
	if port == 0 {
		port = 8080
	}

	relPath, err := filepath.Rel(sourceDir, dockerfilePath)
	if err != nil {
		relPath = filepath.Base(dockerfilePath)
	}

	return Result{
		Runtime:         "docker",
		Framework:       "dockerfile",
		BuildStrategy:   BuildStrategyDockerfile,
		InternalPort:    port,
		HealthCheckPath: "/healthz",
		Confidence:      100,
		Reasons:         []string{"Found Dockerfile"},
		Metadata: map[string]any{
			"dockerfile_path": filepath.ToSlash(relPath),
		},
	}
}

func detectNode(sourceDir string) (Result, error) {
	manifest, err := readPackageJSON(filepath.Join(sourceDir, "package.json"))
	if err != nil {
		return Result{}, err
	}

	packageManager := detectPackageManager(sourceDir)
	installCommand := installCommandFor(sourceDir, packageManager)
	buildCommand := runCommandFor(packageManager, "build")
	startCommand := startCommandFor(sourceDir, manifest, packageManager)
	deps := mergedDependencies(manifest)
	reasons := []string{"Found package.json"}
	metadata := map[string]any{
		"manifest": "package.json",
		"scripts":  sortedKeys(manifest.Scripts),
	}

	if hasDependency(deps, "next") {
		reasons = append(reasons, "Found next dependency")
		return Result{
			Runtime:         "node",
			Framework:       "nextjs",
			PackageManager:  packageManager,
			BuildStrategy:   BuildStrategyGeneratedNode,
			InstallCommand:  installCommand,
			BuildCommand:    buildCommand,
			StartCommand:    startCommand,
			OutputDirectory: ".next",
			InternalPort:    3000,
			HealthCheckPath: "/",
			Confidence:      92,
			Reasons:         reasons,
			Metadata:        metadata,
		}, nil
	}

	if hasDependency(deps, "vite") || exists(sourceDir, "vite.config.js") || exists(sourceDir, "vite.config.ts") || exists(sourceDir, "vite.config.mjs") {
		reasons = append(reasons, "Found Vite config or dependency")
		return Result{
			Runtime:         "node",
			Framework:       "vite",
			PackageManager:  packageManager,
			BuildStrategy:   BuildStrategyGeneratedNode,
			InstallCommand:  installCommand,
			BuildCommand:    buildCommand,
			StartCommand:    "nginx -g 'daemon off;'",
			OutputDirectory: "dist",
			InternalPort:    80,
			HealthCheckPath: "/",
			Confidence:      88,
			Reasons:         reasons,
			Metadata:        metadata,
		}, nil
	}

	if hasAnyDependency(deps, "express", "fastify", "@nestjs/core", "koa", "hono") || startCommand != "" {
		reasons = append(reasons, "Found Node server dependency or start script")
		return Result{
			Runtime:         "node",
			Framework:       "node",
			PackageManager:  packageManager,
			BuildStrategy:   BuildStrategyGeneratedNode,
			InstallCommand:  installCommand,
			BuildCommand:    optionalBuildCommand(manifest, buildCommand),
			StartCommand:    startCommand,
			InternalPort:    3000,
			HealthCheckPath: "/",
			Confidence:      82,
			Reasons:         reasons,
			Metadata:        metadata,
		}, nil
	}

	return Result{
		Runtime:         "node",
		Framework:       "node",
		PackageManager:  packageManager,
		BuildStrategy:   BuildStrategyManual,
		InstallCommand:  installCommand,
		InternalPort:    3000,
		HealthCheckPath: "/",
		Confidence:      45,
		Reasons:         append(reasons, "No supported framework or start command found"),
		Metadata:        metadata,
	}, nil
}

func readPackageJSON(path string) (packageJSON, error) {
	var manifest packageJSON
	content, err := os.ReadFile(path)
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		return manifest, fmt.Errorf("parse package.json: %w", err)
	}
	return manifest, nil
}

func detectPackageManager(sourceDir string) string {
	switch {
	case exists(sourceDir, "pnpm-lock.yaml"):
		return "pnpm"
	case exists(sourceDir, "yarn.lock"):
		return "yarn"
	default:
		return "npm"
	}
}

func installCommandFor(sourceDir, packageManager string) string {
	switch packageManager {
	case "pnpm":
		return "corepack enable && pnpm install --frozen-lockfile"
	case "yarn":
		return "corepack enable && yarn install --frozen-lockfile"
	default:
		if exists(sourceDir, "package-lock.json") || exists(sourceDir, "npm-shrinkwrap.json") {
			return "npm ci"
		}
		return "npm install"
	}
}

func runCommandFor(packageManager, script string) string {
	switch packageManager {
	case "pnpm":
		return "pnpm run " + script
	case "yarn":
		return "yarn " + script
	default:
		return "npm run " + script
	}
}

func startCommandFor(sourceDir string, manifest packageJSON, packageManager string) string {
	if _, ok := manifest.Scripts["start"]; ok {
		return runCommandFor(packageManager, "start")
	}
	for _, candidate := range []string{"server.js", "app.js", "index.js", "src/server.js", "src/app.js", "src/index.js"} {
		if exists(sourceDir, candidate) {
			return "node " + filepath.ToSlash(candidate)
		}
	}
	return ""
}

func optionalBuildCommand(manifest packageJSON, command string) string {
	if _, ok := manifest.Scripts["build"]; ok {
		return command
	}
	return ""
}

func generatedNodeDockerfile(result Result) string {
	installCommand := result.InstallCommand
	if installCommand == "" {
		installCommand = "npm ci"
	}
	startCommand := result.StartCommand
	if startCommand == "" {
		startCommand = "npm run start"
	}
	port := result.InternalPort
	if port == 0 {
		port = 3000
	}

	lines := []string{
		"FROM node:22-alpine",
		"WORKDIR /app",
		"COPY . .",
		"RUN " + installCommand,
	}
	if result.BuildCommand != "" {
		lines = append(lines, "RUN "+result.BuildCommand)
	}
	lines = append(lines,
		fmt.Sprintf("ENV PORT=%d", port),
		fmt.Sprintf("EXPOSE %d", port),
		"CMD "+shellJSON(startCommand),
	)
	return strings.Join(lines, "\n") + "\n"
}

func generatedViteDockerfile(result Result) string {
	installCommand := result.InstallCommand
	if installCommand == "" {
		installCommand = "npm ci"
	}
	buildCommand := result.BuildCommand
	if buildCommand == "" {
		buildCommand = "npm run build"
	}
	outputDirectory := result.OutputDirectory
	if outputDirectory == "" {
		outputDirectory = "dist"
	}
	return strings.Join([]string{
		"FROM node:22-alpine AS build",
		"WORKDIR /app",
		"COPY . .",
		"RUN " + installCommand,
		"RUN " + buildCommand,
		"",
		"FROM nginx:1.27-alpine",
		"WORKDIR /usr/share/nginx/html",
		"RUN rm -rf ./*",
		"COPY --from=build /app/" + filepath.ToSlash(outputDirectory) + " ./",
		"EXPOSE 80",
		`CMD ["nginx", "-g", "daemon off;"]`,
	}, "\n") + "\n"
}

func generatedGoDockerfile(result Result) string {
	port := result.InternalPort
	if port == 0 {
		port = 8080
	}
	return strings.Join([]string{
		"FROM golang:1.22-alpine AS build",
		"WORKDIR /src",
		"COPY . .",
		"RUN go build -o /out/server ./...",
		"",
		"FROM alpine:3.20",
		"WORKDIR /app",
		"COPY --from=build /out/server /app/server",
		fmt.Sprintf("ENV PORT=%d", port),
		fmt.Sprintf("EXPOSE %d", port),
		`CMD ["/app/server"]`,
	}, "\n") + "\n"
}

func generatedStaticDockerfile(result Result) string {
	outputDirectory := result.OutputDirectory
	if outputDirectory == "" || outputDirectory == "." {
		outputDirectory = "."
	}
	return strings.Join([]string{
		"FROM nginx:1.27-alpine",
		"WORKDIR /usr/share/nginx/html",
		"RUN rm -rf ./*",
		"COPY " + filepath.ToSlash(outputDirectory) + " ./",
		"EXPOSE 80",
		`CMD ["nginx", "-g", "daemon off;"]`,
	}, "\n") + "\n"
}

func shellJSON(command string) string {
	encoded, err := json.Marshal([]string{"sh", "-c", command})
	if err != nil {
		return `["sh", "-c", ""]`
	}
	return string(encoded)
}

func exposedPort(dockerfilePath string) int {
	content, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return 0
	}
	matches := regexp.MustCompile(`(?im)^\s*EXPOSE\s+([0-9]+)`).FindSubmatch(content)
	if len(matches) != 2 {
		return 0
	}
	var port int
	_, _ = fmt.Sscanf(string(matches[1]), "%d", &port)
	return port
}

func mergedDependencies(manifest packageJSON) map[string]string {
	deps := map[string]string{}
	for name, version := range manifest.Dependencies {
		deps[name] = version
	}
	for name, version := range manifest.DevDependencies {
		deps[name] = version
	}
	return deps
}

func hasDependency(deps map[string]string, name string) bool {
	_, ok := deps[name]
	return ok
}

func hasAnyDependency(deps map[string]string, names ...string) bool {
	for _, name := range names {
		if hasDependency(deps, name) {
			return true
		}
	}
	return false
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func firstExisting(sourceDir string, names ...string) string {
	for _, name := range names {
		path := filepath.Join(sourceDir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func exists(sourceDir, name string) bool {
	_, err := os.Stat(filepath.Join(sourceDir, name))
	return err == nil
}

func IsGeneratedBuild(strategy string) bool {
	switch strategy {
	case BuildStrategyGeneratedNode, BuildStrategyGeneratedGo, BuildStrategyGeneratedStatic:
		return true
	default:
		return false
	}
}

func IsDeployable(result Result) error {
	if result.BuildStrategy == BuildStrategyManual {
		return errors.New("source requires manual build configuration")
	}
	if result.InternalPort == 0 {
		return errors.New("detected source did not provide an internal port")
	}
	return nil
}
