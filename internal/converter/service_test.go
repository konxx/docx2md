package converter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path   string
		format Format
		ok     bool
	}{
		{path: "report.docx", format: FormatDOCX, ok: true},
		{path: "notes.md", format: FormatMarkdown, ok: true},
		{path: "guide.markdown", format: FormatMarkdown, ok: true},
		{path: "archive.zip", ok: false},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()
			got, err := DetectFormat(test.path)
			if test.ok && err != nil {
				t.Fatalf("expected success, got error: %v", err)
			}
			if !test.ok && err == nil {
				t.Fatalf("expected error, got %q", got)
			}
			if test.ok && got != test.format {
				t.Fatalf("expected %q, got %q", test.format, got)
			}
		})
	}
}

func TestPlanDirectoryNonRecursive(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.docx"))
	mustWrite(t, filepath.Join(root, "b.md"))
	mustWrite(t, filepath.Join(root, "ignore.txt"))
	mustWrite(t, filepath.Join(root, "nested", "c.docx"))

	service := NewService()
	jobs, err := service.Plan(Config{SourcePath: root, Recursive: false})
	if err != nil {
		t.Fatalf("plan failed: %v", err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}

	if filepath.Base(jobs[0].OutputPath) != "a.md" {
		t.Fatalf("unexpected first output: %s", jobs[0].OutputPath)
	}

	if filepath.Base(jobs[1].OutputPath) != "b.docx" {
		t.Fatalf("unexpected second output: %s", jobs[1].OutputPath)
	}

	if filepath.Base(filepath.Dir(jobs[0].OutputPath)) != "converted" {
		t.Fatalf("expected default converted dir, got %s", filepath.Dir(jobs[0].OutputPath))
	}
}

func TestPlanDirectoryRecursive(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "nested", "c.docx"))

	service := NewService()
	jobs, err := service.Plan(Config{SourcePath: root, Recursive: true})
	if err != nil {
		t.Fatalf("plan failed: %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	expected := filepath.Join(root, "converted", "nested", "c.md")
	if jobs[0].OutputPath != expected {
		t.Fatalf("expected output %s, got %s", expected, jobs[0].OutputPath)
	}
}

func TestBuildPandocArgs(t *testing.T) {
	t.Parallel()

	docJob := Job{
		SourcePath: "D:\\sample\\demo.docx",
		OutputPath: "D:\\out\\demo.md",
		Direction:  DirectionDocxToMarkdown,
		MediaDir:   "D:\\out\\demo_media",
	}
	args := buildPandocArgs(docJob, "")
	if len(args) == 0 || args[0] != "--from=docx" {
		t.Fatalf("unexpected docx args: %#v", args)
	}

	mdJob := Job{
		SourcePath: "D:\\sample\\demo.md",
		OutputPath: "D:\\out\\demo.docx",
		Direction:  DirectionMarkdownToDocx,
	}
	mdArgs := buildPandocArgs(mdJob, "D:\\style\\reference.docx")
	foundReference := false
	for _, arg := range mdArgs {
		if arg == "--reference-doc=D:\\style\\reference.docx" {
			foundReference = true
			break
		}
	}
	if !foundReference {
		t.Fatalf("expected reference-doc flag, got %#v", mdArgs)
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := osMkdirAll(filepath.Dir(path)); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := osWriteFile(path); err != nil {
		t.Fatalf("write failed: %v", err)
	}
}

func osMkdirAll(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

func osWriteFile(path string) error {
	return os.WriteFile(path, []byte("sample"), 0o644)
}
