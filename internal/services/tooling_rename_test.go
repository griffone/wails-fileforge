package services

import (
	"testing"

	"fileforge-desktop/internal/models"
)

func TestRenamedJobMovesKeepsOnlySuccessfulInPlaceRenames(t *testing.T) {
	job := models.JobResult{
		ToolID: "tool.files.rename",
		Items: []models.JobResultItem{
			{
				InputPath:  "/tmp/in/a.txt",
				OutputPath: "/tmp/in/a-renamed.txt",
				Success:    true,
				Details:    map[string]any{"restorePath": "/tmp/in/a.txt"},
			},
			{
				InputPath:  "/tmp/in/b.txt",
				OutputPath: "/tmp/in/b-renamed.txt",
				Success:    false,
				Details:    map[string]any{"restorePath": "/tmp/in/b.txt"},
			},
			{
				InputPath:  "/tmp/in/c.txt",
				OutputPath: "/tmp/in/c-renamed.txt",
				Success:    true,
				Details:    map[string]any{},
			},
		},
	}

	moves := renamedJobMoves(job)
	if len(moves) != 1 {
		t.Fatalf("moves = %#v, want one successful rename", moves)
	}
	if moves[0].Source != "/tmp/in/a.txt" || moves[0].Destination != "/tmp/in/a-renamed.txt" {
		t.Fatalf("move = %#v", moves[0])
	}
}

func TestRenamedJobMovesHandlesMissingDetails(t *testing.T) {
	job := models.JobResult{
		ToolID: "tool.files.rename",
		Items: []models.JobResultItem{
			{InputPath: "/tmp/in/a.txt", OutputPath: "/tmp/in/a-renamed.txt", Success: true, Details: nil},
			{InputPath: "  ", OutputPath: "  ", Success: true},
		},
	}

	if moves := renamedJobMoves(job); len(moves) != 0 {
		t.Fatalf("moves = %#v, want none", moves)
	}
}
