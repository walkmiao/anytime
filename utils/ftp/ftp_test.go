package ftp

import "testing"

func TestFTPServer_HandleFile(t *testing.T) {
	client := FTPServer{
		EditDir:   "./edit",
		EditFiles: []string{"port", "device", "trnyx", "trnyc", "trnym"},
	}
	if err := client.HandleFile(); err != nil {
		t.Fatal(err)
	}
}
