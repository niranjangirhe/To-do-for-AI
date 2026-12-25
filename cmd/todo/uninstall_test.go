package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
)

// Windows runs `todo uninstall` a second time after "Delete everything".
func TestUninstallingAgainDoesNotBringTheDataFolderBack(t *testing.T) {
	home := filepath.Join(t.TempDir(), "todo-for-ai")
	// A port of its own: the default one may be the developer's own server.
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	if err := (&config.Config{Port: port, Token: "test", UserName: "Sam"}).Save(home); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := stopForUninstall(ctx, home); err != nil {
		t.Fatal(err)
	}
	if err := removeDataFolder(home); err != nil {
		t.Fatal(err)
	}
	// The second time, with nothing there.
	if err := stopForUninstall(ctx, home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("the data folder is there again: %v", err)
	}
	if err := removeDataFolder(home); err != nil {
		t.Errorf("deleting a folder that is gone already: %v", err)
	}
}

func TestRemoveDataFolderLeavesOtherFoldersAlone(t *testing.T) {
	other := t.TempDir()
	if err := removeDataFolder(other); err == nil {
		t.Error("deleted a folder that isn't ours")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
}
