package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/toolchain"
)

// sevenZipRun runs the optional engine and captures both streams. It is a
// variable so tests can simulate exit codes without a real binary.
var sevenZipRun = func(ctx context.Context, binaryPath string, args []string, cwd string) (string, string, int, error) {
	command := exec.CommandContext(ctx, binaryPath, args...)
	if cwd != "" {
		command.Dir = cwd
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode(), nil
	}

	return stdout.String(), stderr.String(), -1, err
}

func createArchiveWithEngine(ctx context.Context, binary toolchain.SevenZipBinary, outputPath string, parsed archiveCreateRequest, entries []archiveSourceEntry, onProgress func(models.JobProgress)) *ArchiveError {
	staging, err := os.MkdirTemp("", "fileforge-archive-stage-*")
	if err != nil {
		return archiveError(ErrorCodeArchiveEngineFailed, "the staging folder could not be created", nil)
	}
	defer os.RemoveAll(staging)

	for index, entry := range entries {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return archiveError("CANCELED", ctxErr.Error(), nil)
		}
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   len(entries),
				Stage:   "archive",
				Message: fmt.Sprintf("Staging %s", strings.TrimSuffix(entry.Name, "/")),
			})
		}

		target := filepath.Join(staging, filepath.FromSlash(strings.TrimSuffix(entry.Name, "/")))
		if entry.IsDir {
			if mkdirErr := os.MkdirAll(target, 0o755); mkdirErr != nil {
				return archiveError(ErrorCodeArchiveEngineFailed, fmt.Sprintf("%s could not be staged", entry.Name), map[string]any{"entry": entry.Name})
			}
			continue
		}
		if mkdirErr := os.MkdirAll(filepath.Dir(target), 0o755); mkdirErr != nil {
			return archiveError(ErrorCodeArchiveEngineFailed, fmt.Sprintf("%s could not be staged", entry.Name), map[string]any{"entry": entry.Name})
		}
		if linkErr := os.Link(entry.SourcePath, target); linkErr != nil {
			if copyErr := copyArchiveFile(entry.SourcePath, target); copyErr != nil {
				return archiveError(ErrorCodeArchiveReadFailed, fmt.Sprintf("%s could not be staged", entry.Name), map[string]any{"entry": entry.Name})
			}
		}
	}

	args := []string{"a", "-t" + parsed.format, "-mx=" + strconv.Itoa(parsed.level), "-y"}
	if parsed.password != "" {
		// 7-Zip only reads a password from its console prompt, never from a
		// redirected stdin, so the value has to travel as an argument. It is
		// never persisted and never echoed by this app.
		args = append(args, "-p"+parsed.password)
		if parsed.format == archiveFormatZip {
			args = append(args, "-mem=AES256")
		}
	}
	if parsed.encryptHeaders {
		args = append(args, "-mhe=on")
	}
	args = append(args, outputPath, ".")

	stdout, stderr, exitCode, runErr := sevenZipRun(ctx, binary.Path, args, staging)
	if runErr != nil {
		if ctx.Err() != nil {
			return archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return archiveError(ErrorCodeArchiveEngineFailed, "7-Zip could not be started", map[string]any{"engine": binary.Name})
	}
	if exitCode != 0 {
		return archiveError(
			ErrorCodeArchiveEngineFailed,
			fmt.Sprintf("7-Zip failed to create the archive (exit %d)", exitCode),
			map[string]any{"engine": binary.Name, "exitCode": exitCode, "output": tailText(stdout+stderr, 400)},
		)
	}

	return nil
}

func copyArchiveFile(sourcePath, targetPath string) error {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()

	info, err := source.Stat()
	if err != nil {
		return err
	}

	target, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}

	if _, copyErr := io.Copy(target, source); copyErr != nil {
		_ = target.Close()
		_ = os.Remove(targetPath)

		return copyErr
	}

	return target.Close()
}

// verifyArchiveWithEngine runs `7z t`, the engine's own integrity test.
func verifyArchiveWithEngine(ctx context.Context, binary toolchain.SevenZipBinary, archivePath, password string) *ArchiveError {
	args := []string{"t", "-y"}
	if password != "" {
		args = append(args, "-p"+password)
	}
	args = append(args, archivePath)

	stdout, stderr, exitCode, runErr := sevenZipRun(ctx, binary.Path, args, "")
	if runErr != nil {
		if ctx.Err() != nil {
			return archiveError("CANCELED", ctx.Err().Error(), nil)
		}

		return archiveError(ErrorCodeArchiveEngineFailed, "7-Zip could not be started", map[string]any{"engine": binary.Name})
	}
	if exitCode != 0 {
		return archiveError(
			ErrorCodeArchiveVerifyFailed,
			fmt.Sprintf("7-Zip could not verify the written archive (exit %d)", exitCode),
			map[string]any{"engine": binary.Name, "exitCode": exitCode, "output": tailText(stdout+stderr, 400)},
		)
	}

	return nil
}

// listArchiveWithEngine parses `7z l -slt -ba`. A headers-encrypted archive
// without a password makes 7-Zip prompt; the prompt text and the nonzero exit
// become a typed password error instead of a hang, because stdin is not
// attached to a terminal.
func tailText(value string, limit int) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= limit {
		return trimmed
	}

	return trimmed[len(trimmed)-limit:]
}
