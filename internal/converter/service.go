package converter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Format string

const (
	FormatDOCX     Format = "docx"
	FormatMarkdown Format = "markdown"
)

type Direction string

const (
	DirectionDocxToMarkdown Direction = "DOCX -> Markdown"
	DirectionMarkdownToDocx Direction = "Markdown -> DOCX"
)

type Config struct {
	SourcePath    string
	OutputDir     string
	PandocPath    string
	ReferenceDoc  string
	Recursive     bool
	Overwrite     bool
}

type Job struct {
	SourcePath string
	OutputPath string
	Format     Format
	Direction  Direction
	MediaDir   string
}

type Result struct {
	Job        Job
	StartedAt  time.Time
	FinishedAt time.Time
	Output     string
	Detail     string
	Err        error
}

type Service struct{}

func NewService() *Service {
	return &Service{}
}

func Supported(path string) bool {
	_, err := DetectFormat(path)
	return err == nil
}

func DetectFormat(path string) (Format, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".docx":
		return FormatDOCX, nil
	case ".md", ".markdown":
		return FormatMarkdown, nil
	default:
		return "", fmt.Errorf("不支持的文件类型: %s", filepath.Ext(path))
	}
}

func (s *Service) ResolvePandocPath(preferred string) (string, error) {
	candidates := make([]string, 0, 6)
	if preferred != "" {
		candidates = append(candidates, preferred)
	}

	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates,
			filepath.Join(exeDir, "pandoc.exe"),
			filepath.Join(exeDir, "pandoc"),
			filepath.Join(exeDir, "tools", "pandoc", "pandoc.exe"),
			filepath.Join(exeDir, "tools", "pandoc", "pandoc"),
		)
	}

	wd, _ := os.Getwd()
	if wd != "" {
		candidates = append(candidates,
			filepath.Join(wd, "tools", "pandoc", "pandoc.exe"),
			filepath.Join(wd, "tools", "pandoc", "pandoc"),
		)
	}

	for _, candidate := range uniqueStrings(candidates) {
		if candidate == "" {
			continue
		}
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	if lookedUp, err := exec.LookPath("pandoc"); err == nil {
		return lookedUp, nil
	}

	return "", errors.New("未找到 pandoc，可在设置页手动指定 pandoc.exe 路径，或将其放到应用目录下")
}

func (s *Service) Plan(config Config) ([]Job, error) {
	sourcePath := filepath.Clean(strings.TrimSpace(config.SourcePath))
	if sourcePath == "" {
		return nil, errors.New("请先选择要转换的文件或文件夹")
	}

	info, err := os.Stat(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("无法读取来源路径: %w", err)
	}

	if info.IsDir() {
		return s.planDirectory(sourcePath, config)
	}

	job, err := buildSingleJob(sourcePath, pickFileOutputDir(sourcePath, config.OutputDir))
	if err != nil {
		return nil, err
	}

	return []Job{job}, nil
}

func (s *Service) planDirectory(root string, config Config) ([]Job, error) {
	outputRoot := pickDirectoryOutputDir(root, config.OutputDir)
	jobs := make([]Job, 0, 16)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			if path != root && !config.Recursive {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() {
			return nil
		}

		format, err := DetectFormat(path)
		if err != nil {
			return nil
		}

		relativePath, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		job := buildRelativeJob(path, relativePath, outputRoot, format)
		jobs = append(jobs, job)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("扫描文件夹失败: %w", err)
	}

	if len(jobs) == 0 {
		return nil, errors.New("所选文件夹中未找到 docx / md 文件")
	}

	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].SourcePath < jobs[j].SourcePath
	})

	return jobs, nil
}

func (s *Service) Convert(ctx context.Context, job Job, config Config) Result {
	result := Result{
		Job:       job,
		StartedAt: time.Now(),
		Output:    job.OutputPath,
	}

	pandocPath := strings.TrimSpace(config.PandocPath)
	if pandocPath == "" {
		resolved, err := s.ResolvePandocPath("")
		if err != nil {
			result.Err = err
			result.FinishedAt = time.Now()
			return result
		}
		pandocPath = resolved
	}

	if err := prepareOutput(job, config.Overwrite); err != nil {
		result.Err = err
		result.FinishedAt = time.Now()
		return result
	}

	args := buildPandocArgs(job, config.ReferenceDoc)
	cmd := exec.CommandContext(ctx, pandocPath, args...)
	cmd.Dir = filepath.Dir(job.SourcePath)

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	result.Detail = strings.TrimSpace(output.String())
	result.FinishedAt = time.Now()
	if err != nil {
		result.Err = fmt.Errorf("pandoc 执行失败: %w", err)
	}

	return result
}

func buildSingleJob(sourcePath, outputDir string) (Job, error) {
	format, err := DetectFormat(sourcePath)
	if err != nil {
		return Job{}, err
	}
	return buildRelativeJob(sourcePath, filepath.Base(sourcePath), outputDir, format), nil
}

func buildRelativeJob(sourcePath, relativePath, outputRoot string, format Format) Job {
	parent := filepath.Dir(relativePath)
	if parent == "." {
		parent = ""
	}

	baseName := strings.TrimSuffix(filepath.Base(relativePath), filepath.Ext(relativePath))
	targetDir := filepath.Join(outputRoot, parent)

	if format == FormatDOCX {
		return Job{
			SourcePath: sourcePath,
			OutputPath: filepath.Join(targetDir, baseName+".md"),
			Format:     format,
			Direction:  DirectionDocxToMarkdown,
			MediaDir:   filepath.Join(targetDir, baseName+"_media"),
		}
	}

	return Job{
		SourcePath: sourcePath,
		OutputPath: filepath.Join(targetDir, baseName+".docx"),
		Format:     format,
		Direction:  DirectionMarkdownToDocx,
	}
}

func buildPandocArgs(job Job, referenceDoc string) []string {
	switch job.Direction {
	case DirectionDocxToMarkdown:
		return []string{
			"--from=docx",
			"--to=gfm+tex_math_dollars+pipe_tables",
			"--standalone",
			"--wrap=none",
			"--extract-media=" + job.MediaDir,
			"--output=" + job.OutputPath,
			job.SourcePath,
		}
	default:
		args := []string{
			"--from=gfm+tex_math_dollars+pipe_tables",
			"--to=docx",
			"--standalone",
			"--output=" + job.OutputPath,
		}
		if strings.TrimSpace(referenceDoc) != "" {
			args = append(args, "--reference-doc="+referenceDoc)
		}
		args = append(args, job.SourcePath)
		return args
	}
}

func prepareOutput(job Job, overwrite bool) error {
	outputDir := filepath.Dir(job.OutputPath)
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}

	if exists(job.OutputPath) && !overwrite {
		return fmt.Errorf("输出文件已存在: %s", job.OutputPath)
	}

	if job.MediaDir != "" {
		if exists(job.MediaDir) && !overwrite {
			return fmt.Errorf("媒体目录已存在: %s", job.MediaDir)
		}
		if overwrite && exists(job.MediaDir) {
			if err := os.RemoveAll(job.MediaDir); err != nil {
				return fmt.Errorf("清理旧媒体目录失败: %w", err)
			}
		}
	}

	return nil
}

func pickFileOutputDir(sourcePath, configured string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return filepath.Dir(sourcePath)
}

func pickDirectoryOutputDir(sourceRoot, configured string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return filepath.Join(sourceRoot, "converted")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
