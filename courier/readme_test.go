package courier_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every piece of Go in the README's Courier section compiles.
func TestTheReadmeCodeCompiles(t *testing.T) {
	text := string(readFile(t, "../README.md"))
	_, section, found := strings.Cut(text, "\n## Courier API")
	if !found {
		t.Fatal("no Courier API section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(section, -1)
	if len(blocks) < 7 {
		t.Fatal("blocks:", len(blocks))
	}
	for i, block := range blocks {
		code := block[1]
		if !strings.HasPrefix(code, "package ") {
			code = `package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

var (
	_ = errors.As
	_ = fmt.Sprint
	_ = log.Print
	_ = time.Now
)

func fragment(ctx context.Context, client *courier.CourierClient, jobID, stopID, riderID, code string, location courier.RiderLocation) error {
` + code + `
	return nil
}

func main() {}
`
		}
		file := filepath.Join(t.TempDir(), "readme.go")
		if err := os.WriteFile(file, []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("go", "build", "-o", os.DevNull, file).CombinedOutput(); err != nil {
			t.Errorf("block %d: %v\n%s", i+1, err, out)
		}
	}
}
