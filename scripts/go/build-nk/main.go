// Command build-nk builds the nk CLI with Windows VERSIONINFO metadata.
//
// The resource is generated in a temporary .syso file inside cmd/nk, used for
// the go build, and removed afterwards. The repository therefore does not need
// to commit a binary resource object.
//
// Usage:
//
//	go run ./scripts/go/build-nk -o nk.exe
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"narak"
)

const (
	defaultProduct     = "nk"
	defaultDescription = "pure-Go document converter, classifier, and detector"
)

// defaultVersion 은 CHANGELOG.md 의 버전에 VERSIONINFO 가 요구하는 넷째 자리를 붙인 값이다.
var defaultVersion = narak.Version() + ".0"

type config struct {
	output      string
	goos        string
	goarch      string
	company     string
	product     string
	description string
	version     string
	copyright   string
	trimpath    bool
	buildvcs    bool
}

func main() {
	goos := flag.String("goos", runtime.GOOS, "target operating system")
	goarch := flag.String("goarch", runtime.GOARCH, "target architecture")
	output := flag.String("o", "", "output path (default: nk.exe on Windows, nk elsewhere)")
	company := flag.String("company", "", "CompanyName metadata (optional)")
	product := flag.String("product", defaultProduct, "ProductName metadata")
	description := flag.String("description", defaultDescription, "FileDescription metadata")
	version := flag.String("version", defaultVersion, "four-part file and product version")
	copyright := flag.String("copyright", "", "LegalCopyright metadata (optional)")
	trimpath := flag.Bool("trimpath", true, "pass -trimpath to go build")
	buildvcs := flag.Bool("buildvcs", false, "embed VCS information")
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "build-nk: unexpected arguments:", strings.Join(flag.Args(), " "))
		os.Exit(2)
	}
	if *output == "" {
		*output = "nk"
		if *goos == "windows" {
			*output = "nk.exe"
		}
	}

	cfg := config{
		output:      *output,
		goos:        *goos,
		goarch:      *goarch,
		company:     *company,
		product:     *product,
		description: *description,
		version:     *version,
		copyright:   *copyright,
		trimpath:    *trimpath,
		buildvcs:    *buildvcs,
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "build-nk:", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	if cfg.product == "" {
		return fmt.Errorf("product must not be empty")
	}
	if cfg.goos == "" || cfg.goarch == "" {
		return fmt.Errorf("goos and goarch must not be empty")
	}

	var resourcePath string
	if cfg.goos == "windows" {
		info, err := newVersionInfo(cfg)
		if err != nil {
			return err
		}
		obj, err := buildResourceObject(cfg.goarch, info)
		if err != nil {
			return err
		}
		resourcePath = filepath.Join("cmd", "nk",
			fmt.Sprintf("zz_winres_%d_%s_%s.syso", os.Getpid(), cfg.goos, cfg.goarch))
		if err := os.WriteFile(resourcePath, obj, 0o600); err != nil {
			return fmt.Errorf("write resource: %w", err)
		}
		defer os.Remove(resourcePath)
	}

	args := []string{"build"}
	if cfg.trimpath {
		args = append(args, "-trimpath")
	}
	if !cfg.buildvcs {
		args = append(args, "-buildvcs=false")
	}
	args = append(args, "-o", cfg.output, "./cmd/nk")

	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS="+cfg.goos,
		"GOARCH="+cfg.goarch,
		"GOPROXY=off",
		"GOSUMDB=off",
		"GOTOOLCHAIN=local",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		text := strings.TrimRight(string(out), "\r\n")
		if text == "" {
			return fmt.Errorf("go build: %w", err)
		}
		return fmt.Errorf("go build: %w\n%s", err, text)
	}
	if _, err := os.Stat(cfg.output); err != nil {
		return fmt.Errorf("build output %q: %w", cfg.output, err)
	}
	return nil
}
