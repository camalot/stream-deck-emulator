package tests

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type workflowStep struct {
	Name string
	Uses string
	If   string
	Run  string
	With map[string]string
	Env  map[string]string
}

type workflowJob struct {
	Needs    any
	Uses     string
	Steps    []workflowStep
	Strategy struct {
		Matrix struct {
			Include []struct{ Language string }
		}
	}
}

type workflow struct {
	On struct {
		Push     struct{ Tags []string }
		Dispatch struct {
			Inputs map[string]struct {
				Type    string
				Default bool
			}
		} `yaml:"workflow_dispatch"`
	} `yaml:"on"`
	Jobs map[string]workflowJob
}

func readWorkflow(t *testing.T, name string) workflow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", ".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	var result workflow
	if err := yaml.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func stepNamed(t *testing.T, job workflowJob, name string) workflowStep {
	t.Helper()
	for _, step := range job.Steps {
		if step.Name == name {
			return step
		}
	}
	t.Fatalf("missing step %q", name)
	return workflowStep{}
}

func TestReleaseWorkflowGates(t *testing.T) {
	ci := readWorkflow(t, "ci.yml")
	checks, codeql, test := ci.Jobs["checks"], ci.Jobs["codeql"], ci.Jobs["test"]
	for _, name := range []string{"Check spelling", "Lint", "Vet", "Check vulnerabilities"} {
		stepNamed(t, checks, name)
	}
	if codeql.Needs != "checks" || test.Needs != "codeql" {
		t.Fatal("CI tests must follow checks and CodeQL")
	}
	var languages []string
	for _, entry := range codeql.Strategy.Matrix.Include {
		languages = append(languages, entry.Language)
	}
	if !slices.Contains(languages, "go") || !slices.Contains(languages, "actions") {
		t.Fatalf("CodeQL languages: %v", languages)
	}
	if !strings.HasPrefix(stepNamed(t, codeql, "Initialize CodeQL").Uses, "github/codeql-action/init@") ||
		!strings.HasPrefix(stepNamed(t, codeql, "Analyze CodeQL").Uses, "github/codeql-action/analyze@") {
		t.Fatal("CodeQL must initialize and analyze")
	}
	for _, name := range []string{"Check Go formatting", "Build", "Test Go", "Test Node", "Test web UI"} {
		stepNamed(t, test, name)
	}

	release := readWorkflow(t, "release.yml")
	if !slices.Contains(release.On.Push.Tags, "v*") {
		t.Fatal("release must run for version tags")
	}
	input, ok := release.On.Dispatch.Inputs["dry_run"]
	if !ok || input.Type != "boolean" || !input.Default {
		t.Fatal("manual release must default to a dry run")
	}
	needs, _ := release.Jobs["release"].Needs.([]any)
	if release.Jobs["checks"].Uses != "$/.github/workflows/ci.yml" || !slices.Contains(needs, any("checks")) {
		t.Fatal("release must wait for reusable CI")
	}
	job := release.Jobs["release"]
	dry, publish := stepNamed(t, job, "Build dry-run release"), stepNamed(t, job, "Publish release")
	if dry.If != "github.event_name == 'workflow_dispatch' && inputs.dry_run" ||
		!strings.Contains(dry.Uses, "goreleaser/goreleaser-action@") ||
		!slices.Contains(strings.Fields(dry.With["args"]), "--snapshot") ||
		dry.Env["SD_EMULATOR_DRY_RUN"] != "true" {
		t.Fatal("dry run must use the non-publishing GoReleaser snapshot")
	}
	if publish.If != "github.event_name != 'workflow_dispatch' || !inputs.dry_run" ||
		!strings.Contains(publish.Uses, "goreleaser/goreleaser-action@") ||
		slices.Contains(strings.Fields(publish.With["args"]), "--snapshot") {
		t.Fatal("publication must be separate from the dry run")
	}
	tag := stepNamed(t, job, "Require a version tag for publishing")
	if tag.If != publish.If || !strings.Contains(tag.Run, "refs/tags/v*") || !strings.Contains(tag.Run, "exit 1") {
		t.Fatal("publishing must require a version tag")
	}
	if stepNamed(t, job, "Upload dry-run artifacts").If != dry.If {
		t.Fatal("dry-run artifacts must only be uploaded for a dry run")
	}
}
