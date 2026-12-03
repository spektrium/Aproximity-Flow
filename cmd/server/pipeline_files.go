package main

import (
	"context"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/git"
)

// gitDocuments adapts the Git client to the compiler's file source.
type gitDocuments struct{ *git.Store }

func (g gitDocuments) Resolve(ctx context.Context, projectID uuid.UUID, ref string) (string, string, error) {
	return g.ResolveRef(ctx, projectID, ref)
}

func (g gitDocuments) Files(ctx context.Context, projectID uuid.UUID, sha string) ([]compiler.PipelineFile, error) {
	files, err := g.ListPipelineFiles(ctx, projectID, sha)
	if err != nil {
		return nil, err
	}
	out := make([]compiler.PipelineFile, len(files))
	for i, file := range files {
		out[i] = compiler.PipelineFile{Path: file.Path, Source: file.Source}
	}
	return out, nil
}

func (g gitDocuments) File(ctx context.Context, projectID uuid.UUID, sha, path string) (string, error) {
	return g.ReadPipelineFile(ctx, projectID, sha, path)
}
