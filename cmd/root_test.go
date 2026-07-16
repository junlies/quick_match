package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func executeForTest(args ...string) error {
	command := NewRootCommand()
	command.SetArgs(args)
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	return command.Execute()
}

func TestRootCommandHasSubcommands(t *testing.T) {
	root := NewRootCommand()
	names := map[string]bool{}
	for _, command := range root.Commands() {
		names[command.Name()] = true
	}

	for _, name := range []string{"order", "match", "settle", "migrate"} {
		if !names[name] {
			t.Fatalf("subcommands = %v, want %s", names, name)
		}
	}
}

func TestOrderCommandRunsWithoutSymbol(t *testing.T) {
	if err := executeForTest("order"); err != nil {
		t.Fatalf("order command error = %v", err)
	}
}

func TestMatchCommandRequiresSymbol(t *testing.T) {
	if err := executeForTest("match"); err == nil {
		t.Fatal("match command succeeded without --symbol")
	}
}

func TestSettleCommandRequiresSymbol(t *testing.T) {
	if err := executeForTest("settle"); err == nil {
		t.Fatal("settle command succeeded without --symbol")
	}
}

func TestMatchCommandRunsWithSymbol(t *testing.T) {
	if err := executeForTest("match", "--symbol", "BTC-USDT"); err != nil {
		t.Fatalf("match command error = %v", err)
	}
}

func TestSettleCommandRunsWithSymbol(t *testing.T) {
	if err := executeForTest("settle", "--symbol", "BTC-USDT"); err != nil {
		t.Fatalf("settle command error = %v", err)
	}
}

func TestRootPersistentFlags(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte("log_level: info\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := executeForTest("--config", configPath, "--log-level", "debug", "order"); err != nil {
		t.Fatalf("root flags error = %v", err)
	}
}

func TestMigrateCommandRuns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "migrate.db")
	if err := executeForTest("migrate", "--db-driver", "sqlite", "--db-dsn", dbPath); err != nil {
		t.Fatalf("migrate command error = %v", err)
	}
}
