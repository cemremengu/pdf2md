package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCommandWritesConvertedMarkdownToStdout(t *testing.T) {
	inputPath := writeTempFile(t, "input.pdf", []byte("pdf bytes"))

	var stdout bytes.Buffer
	cmd := newCommand(func(got []byte) ([]byte, error) {
		if string(got) != "pdf bytes" {
			t.Fatalf("converter input = %q, want %q", got, "pdf bytes")
		}
		return []byte("# Markdown\n"), nil
	})
	cmd.Writer = &stdout
	cmd.ErrWriter = io.Discard

	if err := cmd.Run(context.Background(), []string{"pdf2md", inputPath}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "# Markdown\n" {
		t.Fatalf("stdout = %q, want %q", got, "# Markdown\n")
	}
}

func TestCommandWritesConvertedMarkdownToOutputFile(t *testing.T) {
	inputPath := writeTempFile(t, "input.pdf", []byte("pdf bytes"))
	outputPath := filepath.Join(t.TempDir(), "output.md")

	var stdout bytes.Buffer
	cmd := newCommand(func([]byte) ([]byte, error) {
		return []byte("# Markdown\n"), nil
	})
	cmd.Writer = &stdout
	cmd.ErrWriter = io.Discard

	if err := cmd.Run(context.Background(), []string{"pdf2md", "-o", outputPath, inputPath}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(got) != "# Markdown\n" {
		t.Fatalf("output file = %q, want %q", got, "# Markdown\n")
	}
}

func TestCommandReadsPDFBytesFromStdin(t *testing.T) {
	var stdout bytes.Buffer
	cmd := newCommand(func(got []byte) ([]byte, error) {
		if string(got) != "stdin pdf bytes" {
			t.Fatalf("converter input = %q, want %q", got, "stdin pdf bytes")
		}
		return []byte("# Markdown\n"), nil
	})
	cmd.Reader = bytes.NewBufferString("stdin pdf bytes")
	cmd.Writer = &stdout
	cmd.ErrWriter = io.Discard

	if err := cmd.Run(context.Background(), []string{"pdf2md", "-"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "# Markdown\n" {
		t.Fatalf("stdout = %q, want %q", got, "# Markdown\n")
	}
}

func TestCommandRequiresExactlyOneInput(t *testing.T) {
	cmd := newCommand(func([]byte) ([]byte, error) {
		return nil, errors.New("converter should not be called")
	})
	cmd.Writer = io.Discard
	cmd.ErrWriter = io.Discard

	if err := cmd.Run(context.Background(), []string{"pdf2md"}); err == nil {
		t.Fatal("Run() error = nil, want error")
	}
}

func writeTempFile(t *testing.T, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}
