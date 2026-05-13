package runner

import (
	"context"
	"errors"
	"testing"
)

func TestExplainDeploymentError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		category string
	}{
		{
			name:     "source fetch",
			err:      errors.New("source fetch failed: exit status 128"),
			category: "SOURCE_FETCH_FAILED",
		},
		{
			name:     "source detection",
			err:      errors.New("source detection failed: source requires manual build configuration"),
			category: "SOURCE_DETECTION_FAILED",
		},
		{
			name:     "build command",
			err:      errors.New("build command failed: exit status 1"),
			category: "BUILD_FAILED",
		},
		{
			name:     "container start",
			err:      errors.New("container start failed: port is already allocated"),
			category: "CONTAINER_START_FAILED",
		},
		{
			name:     "health check",
			err:      errors.New("health check failed: connection refused"),
			category: "HEALTH_CHECK_FAILED",
		},
		{
			name:     "context cancelled",
			err:      context.Canceled,
			category: "DEPLOYMENT_CANCELLED",
		},
		{
			name:     "unknown",
			err:      errors.New("unexpected worker issue"),
			category: "DEPLOYMENT_FAILED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			explanation := explainDeploymentError(tt.err)
			if explanation.Category != tt.category {
				t.Fatalf("expected category %s, got %s", tt.category, explanation.Category)
			}
			if explanation.Summary == "" {
				t.Fatal("expected summary")
			}
			if len(explanation.SuggestedFixes) == 0 {
				t.Fatal("expected suggested fixes")
			}
		})
	}
}
