package toolchain

import (
	"errors"
	"testing"
)

func TestResolveSevenZipPrefersSevenZip(t *testing.T) {
	lookPath := func(name string) (string, error) {
		switch name {
		case "7z":
			return "/usr/bin/7z", nil
		case "7za":
			return "/usr/bin/7za", nil
		default:
			return "", errors.New("not found")
		}
	}

	binary, ok := ResolveSevenZip(lookPath)
	if !ok {
		t.Fatal("expected the engine to resolve")
	}
	if binary.Name != "7z" || binary.Path != "/usr/bin/7z" {
		t.Fatalf("resolved %+v, want 7z at /usr/bin/7z", binary)
	}
}

func TestResolveSevenZipFallsBackToReducedBuild(t *testing.T) {
	lookPath := func(name string) (string, error) {
		if name == "7za" {
			return "/opt/7za", nil
		}

		return "", errors.New("not found")
	}

	binary, ok := ResolveSevenZip(lookPath)
	if !ok {
		t.Fatal("expected the reduced build to resolve")
	}
	if binary.Name != "7za" {
		t.Fatalf("resolved %q, want 7za", binary.Name)
	}
}

func TestResolveSevenZipMissing(t *testing.T) {
	binary, ok := ResolveSevenZip(func(string) (string, error) {
		return "", errors.New("not found")
	})
	if ok {
		t.Fatalf("expected no engine, got %+v", binary)
	}
}
