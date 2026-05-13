package runner

import (
	"context"
	"errors"
	"strings"
)

type deploymentErrorExplanation struct {
	Category       string   `json:"category"`
	Summary        string   `json:"summary"`
	LikelyCauses   []string `json:"likely_causes"`
	SuggestedFixes []string `json:"suggested_fixes"`
}

func explainDeploymentError(cause error) deploymentErrorExplanation {
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	normalized := strings.ToLower(message)

	switch {
	case strings.Contains(normalized, "source fetch failed"):
		return deploymentErrorExplanation{
			Category: "SOURCE_FETCH_FAILED",
			Summary:  "Source code could not be prepared for deployment.",
			LikelyCauses: []string{
				"Repository URL is not public or cannot be reached by the worker.",
				"Requested branch does not exist.",
				"Local source path is outside the workspace root.",
			},
			SuggestedFixes: []string{
				"Use a public HTTPS Git URL for V1 deployments.",
				"Check the branch name and repository URL.",
				"Use a source_path inside the configured workspace root.",
			},
		}
	case strings.Contains(normalized, "source detection failed"):
		return deploymentErrorExplanation{
			Category: "SOURCE_DETECTION_FAILED",
			Summary:  "Application type could not be detected automatically.",
			LikelyCauses: []string{
				"No Dockerfile, package.json, go.mod, or index.html was found.",
				"Project layout uses a subdirectory that is not configured yet.",
			},
			SuggestedFixes: []string{
				"Add a Dockerfile to the repository.",
				"Deploy from the application subdirectory.",
				"Add one supported manifest: package.json, go.mod, or index.html.",
			},
		}
	case strings.Contains(normalized, "build command failed"):
		return deploymentErrorExplanation{
			Category: "BUILD_FAILED",
			Summary:  "Application image build failed.",
			LikelyCauses: []string{
				"Dependency installation failed.",
				"Build command returned a non-zero exit code.",
				"Dockerfile or generated Dockerfile could not build the app.",
			},
			SuggestedFixes: []string{
				"Check build logs immediately before this error.",
				"Verify the app builds locally with the same package manager.",
				"Add or adjust Dockerfile if the generated plan is not enough.",
			},
		}
	case strings.Contains(normalized, "container start failed"):
		return deploymentErrorExplanation{
			Category: "CONTAINER_START_FAILED",
			Summary:  "Container could not be started after the image was built.",
			LikelyCauses: []string{
				"Start command exits immediately.",
				"Image does not expose or listen on the expected internal port.",
				"Docker runtime rejected the container configuration.",
			},
			SuggestedFixes: []string{
				"Check container logs for the app start error.",
				"Make sure the app listens on 0.0.0.0 and the detected port.",
				"Add a Dockerfile for custom runtime requirements.",
			},
		}
	case strings.Contains(normalized, "health check failed"):
		return deploymentErrorExplanation{
			Category: "HEALTH_CHECK_FAILED",
			Summary:  "Application started but did not pass the health check.",
			LikelyCauses: []string{
				"Application is listening on a different port.",
				"Health check path returns an error or needs more startup time.",
				"Application only listens on localhost inside the container.",
			},
			SuggestedFixes: []string{
				"Set the correct internal port for the app.",
				"Set health_check_path to an endpoint that returns 2xx or 3xx.",
				"Make sure the app binds to 0.0.0.0 inside the container.",
			},
		}
	case errors.Is(cause, context.Canceled):
		return deploymentErrorExplanation{
			Category: "DEPLOYMENT_CANCELLED",
			Summary:  "Deployment was cancelled before it finished.",
			LikelyCauses: []string{
				"Worker process stopped or deployment context was cancelled.",
			},
			SuggestedFixes: []string{
				"Retry the deployment when the worker is running.",
			},
		}
	default:
		return deploymentErrorExplanation{
			Category: "DEPLOYMENT_FAILED",
			Summary:  "Deployment failed before it could be completed.",
			LikelyCauses: []string{
				"Worker encountered an unexpected error.",
				"Underlying command returned a non-zero exit code.",
			},
			SuggestedFixes: []string{
				"Check the deployment logs before this message.",
				"Retry after fixing the reported command or runtime error.",
			},
		}
	}
}
