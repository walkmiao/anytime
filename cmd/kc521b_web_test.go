package cmd

import "testing"

func TestKC521BDefaultWebBinding(t *testing.T) {
	if rootCmd.RunE == nil {
		t.Fatal("root command has no default action")
	}
	if err := rootCmd.Args(rootCmd, []string{"unexpected"}); err == nil {
		t.Fatal("unknown positional arguments accepted")
	}
	enabled, err := kc521bWebCmd.Flags().GetBool("password")
	if err != nil || enabled {
		t.Fatal("password option must default to false")
	}
	if kc521bWebCmd.RunE == nil {
		t.Fatal("explicit web command has no action")
	}
	addr, err := kc521bWebCmd.Flags().GetString("addr")
	if err != nil || addr != ":8080" {
		t.Fatalf("unexpected default address %q: %v", addr, err)
	}
}
