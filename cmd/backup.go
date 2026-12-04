package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/abanoub-samy-farhan/safe-pass/tui"
)

var backupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Create an encrypted snapshot of the whole vault",
	RunE: func(cmd *cobra.Command, args []string) error {
		path, n, err := vault.Backup(context.Background())
		if err != nil {
			return failure(err.Error())
		}
		success("Backed up %d secrets to %s", n, codeStyle.Render(path))
		return nil
	},
}

var restoreCmd = &cobra.Command{
	Use:   "restore",
	Short: "Restore secrets from a backup snapshot (interactive)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTUI(cmd, tui.Options{Start: tui.ScreenBackups})
	},
}

func init() {
	rootCmd.AddCommand(backupCmd, restoreCmd)
}
