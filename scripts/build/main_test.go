package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestNativeCommand(t *testing.T) {
	args := []string{"kc521b", "web", "--password", "--addr", ":9090"}
	cmd, err := nativeCommand(filepath.Join(t.TempDir(), "output with spaces"), args)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(cmd.Path) || filepath.Base(cmd.Path) != binaryName(runtime.GOOS, runtime.GOARCH) {
		t.Fatalf("unexpected path: %s", cmd.Path)
	}
	if !reflect.DeepEqual(cmd.Args[1:], args) {
		t.Fatalf("arguments changed: %v", cmd.Args)
	}
	if cmd.Stdin != os.Stdin || cmd.Stdout != os.Stdout || cmd.Stderr != os.Stderr {
		t.Fatal("stdio not inherited")
	}
}
