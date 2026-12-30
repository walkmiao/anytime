package cmd

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestExplorerLaunchNotBlocked(t *testing.T) {
	if cobra.MousetrapHelpText != "" {
		t.Fatal("Explorer launches must reach the default Web action without the Cobra mousetrap")
	}
}
