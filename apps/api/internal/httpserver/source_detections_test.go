package httpserver

import "testing"

func TestValidateCreateSourceDetection(t *testing.T) {
	tests := []struct {
		name    string
		req     createSourceDetectionRequest
		wantErr bool
	}{
		{
			name:    "missing source",
			req:     createSourceDetectionRequest{},
			wantErr: true,
		},
		{
			name: "both sources",
			req: createSourceDetectionRequest{
				SourcePath: stringPtr("examples/go-hello-app"),
				GitURL:     stringPtr("https://github.com/example/repo.git"),
			},
			wantErr: true,
		},
		{
			name: "local path",
			req: createSourceDetectionRequest{
				SourcePath: stringPtr("examples/go-hello-app"),
			},
			wantErr: false,
		},
		{
			name: "public git url",
			req: createSourceDetectionRequest{
				GitURL: stringPtr("https://github.com/example/repo.git"),
			},
			wantErr: false,
		},
		{
			name: "private git url",
			req: createSourceDetectionRequest{
				GitURL: stringPtr("git@github.com:example/repo.git"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCreateSourceDetection(tt.req)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func stringPtr(value string) *string {
	return &value
}
