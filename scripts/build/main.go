// Command build provides shell-independent release builds for GNU Make.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	out := flag.String("out", "dist", "output directory")
	target := flag.String("target", "native", "native, windows, linux, macos, all")
	clean := flag.Bool("clean", false, "remove known build outputs only")
	launch := flag.Bool("run", false, "build and launch native binary; arguments follow --")
	flag.Parse()
	if *launch && (*clean || *target != "native") {
		fmt.Fprintln(os.Stderr, "-run requires native target and cannot be combined with -clean")
		os.Exit(1)
	}
	if err := run(*out, *target, *clean); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *launch {
		cmd, err := nativeCommand(*out, flag.Args())
		if err == nil {
			err = cmd.Run()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			if e, ok := err.(*exec.ExitError); ok {
				os.Exit(e.ExitCode())
			}
			os.Exit(1)
		}
	}
}

func nativeCommand(out string, args []string) (*exec.Cmd, error) {
	path, err := filepath.Abs(filepath.Join(out, binaryName(runtime.GOOS, runtime.GOARCH)))
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd, nil
}

func run(out, target string, clean bool) error {
	platforms := []string{"windows", "linux", "darwin"}
	if clean {
		// Never recursively delete a user-supplied directory.
		for _, platform := range platforms {
			for _, arch := range []string{"amd64", "arm64"} {
				if err := os.Remove(filepath.Join(out, binaryName(platform, arch))); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
		}
		if err := os.Remove(filepath.Join(out, binaryName(runtime.GOOS, runtime.GOARCH))); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	type pair struct{ platform, arch string }
	var targets []pair
	switch target {
	case "native":
		targets = append(targets, pair{runtime.GOOS, runtime.GOARCH})
	case "all", "windows", "linux", "macos":
		for _, platform := range platforms {
			name := platform
			if name == "darwin" {
				name = "macos"
			}
			if target != "all" && target != name {
				continue
			}
			for _, arch := range []string{"amd64", "arm64"} {
				targets = append(targets, pair{platform, arch})
			}
		}
	default:
		return fmt.Errorf("unknown target %q", target)
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for _, t := range targets {
		dest := filepath.Join(out, binaryName(t.platform, t.arch))
		fmt.Println("Building", dest)
		cmd := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", dest, ".")
		// Replace inherited target variables rather than relying on duplicate env keys.
		for _, entry := range os.Environ() {
			key := strings.SplitN(entry, "=", 2)[0]
			if !strings.EqualFold(key, "GOOS") && !strings.EqualFold(key, "GOARCH") && !strings.EqualFold(key, "CGO_ENABLED") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, "GOOS="+t.platform, "GOARCH="+t.arch, "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s/%s: %w", t.platform, t.arch, err)
		}
	}
	return nil
}

func binaryName(platform, arch string) string {
	name := "anytime-" + platform + "-" + arch
	if platform == "windows" {
		name += ".exe"
	}
	return name
}
