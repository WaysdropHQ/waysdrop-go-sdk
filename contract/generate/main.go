// Command generate writes the files courier/generated_*.go from the Courier
// API contract in contract/courier: every type, error code, webhook event and
// method, with the contract's own words as comments.
//
// Run it from the repository's root:
//
//	go run ./contract/generate                                  # write the Go files again
//	go run ./contract/generate -spec ../waysdrop-api-spec -ref origin/v2   # copy the contract first
//
// A schema shape it does not know is an error, never a guess.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/internal/contract"
)

const (
	contractDir = "contract/courier"
	outputDir   = "courier"
)

func main() {
	spec := flag.String("spec", "", "a checkout of waysdrop-api-spec to copy the contract from")
	ref := flag.String("ref", "HEAD", "the commit or branch of that checkout")
	flag.Parse()
	if err := run(*spec, *ref); err != nil {
		fmt.Fprintln(os.Stderr, "generate:", err)
		os.Exit(1)
	}
}

func run(spec, ref string) error {
	if spec != "" {
		if err := copyContract(spec, ref, contractDir); err != nil {
			return err
		}
	}
	files, err := generate(contractDir)
	if err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(outputDir, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// copyContract reads the files from git, so the checkout's working tree does not matter.
func copyContract(spec, ref, dir string) error {
	git := func(args ...string) ([]byte, error) {
		out, err := exec.Command("git", append([]string{"-C", spec}, args...)...).Output()
		if err != nil {
			return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
		}
		return out, nil
	}
	commit, err := git("rev-parse", ref+"^{commit}")
	if err != nil {
		return err
	}
	sha := strings.TrimSpace(string(commit))
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	copyFile := func(path string) error {
		content, err := git("show", sha+":"+path)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, content, 0o644)
	}
	for _, path := range []string{
		contract.OpenAPIFile,
		contract.EventSchemas + "/envelope.json",
		contract.EventFixtures + "/signature.json",
		// The website's test button sends it: an event this SDK does not type.
		contract.EventFixtures + "/ping.json",
	} {
		if err := copyFile(path); err != nil {
			return err
		}
	}
	loaded, err := contract.Load(dir)
	if err != nil {
		return err
	}
	for _, event := range loaded.Events() {
		if err := copyFile(contract.EventSchemas + "/" + event.Type + ".v1.json"); err != nil {
			return err
		}
		if err := copyFile(contract.EventFixtures + "/" + event.Type + ".json"); err != nil {
			return err
		}
	}
	source, err := json.MarshalIndent(struct {
		Repository string `json:"repository"`
		Commit     string `json:"commit"`
	}{"waysdrop-api-spec", sha}, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "SOURCE.json"), append(source, '\n'), 0o644)
}
