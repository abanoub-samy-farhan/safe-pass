package cmd

import (
	"fmt"

	"github.com/atotto/clipboard"
	"github.com/spf13/cobra"

	"github.com/abanoub-samy-farhan/safe-pass/tui"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

var passgenCmd = &cobra.Command{
	Use:   "passgen [-l length] [-s] [-n]",
	Short: "Generate a strong password (interactive without flags)",
	Long: `Generate a cryptographically secure password.

Without flags (in a terminal) an interactive generator opens. With flags the
password is printed and copied to the clipboard; when stdout is a pipe only
the password is printed, so it can be fed into other commands.`,
	Example: `  safe-pass passgen
  safe-pass passgen -l 24 -s -n
  safe-pass passgen -l 24 -s -n | safe-pass add -d github -t work`,
	Annotations: map[string]string{annNoEnv: "true"},
	RunE: func(cmd *cobra.Command, args []string) error {
		interactive, _ := cmd.Flags().GetBool("interactive")
		if interactive || (cmd.Flags().NFlag() == 0 && isTTY()) {
			// the generator can save into the vault, so it needs to be unlocked
			if err := openVault(true); err != nil {
				return err
			}
			return runTUI(cmd, tui.Options{Start: tui.ScreenGen})
		}

		length, _ := cmd.Flags().GetInt("length")
		opts := utils.GenOptions{Length: length}
		opts.Symbols, _ = cmd.Flags().GetBool("special-characters")
		opts.Numbers, _ = cmd.Flags().GetBool("numbers")
		opts.NoAmbiguous, _ = cmd.Flags().GetBool("no-ambiguous")
		if length < 4 || length > 1024 {
			return failure("length must be between 4 and 1024")
		}
		pw := utils.GeneratePassword(opts)

		if !isTTY() {
			fmt.Println(pw)
			return nil
		}
		_, strength := utils.Strength(opts.Entropy())
		fmt.Println(codeStyle.Bold(true).Render(pw))
		fmt.Println(hintStyle.Render(fmt.Sprintf("%.0f bits · %s", opts.Entropy(), strength)))
		if err := clipboard.WriteAll(pw); err == nil {
			success("Copied to your clipboard")
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(passgenCmd)
	passgenCmd.Flags().IntP("length", "l", 20, "length of the password")
	passgenCmd.Flags().BoolP("special-characters", "s", false, "include special characters")
	passgenCmd.Flags().BoolP("numbers", "n", false, "include numbers")
	passgenCmd.Flags().BoolP("no-ambiguous", "x", false, "avoid look-alike characters (l, 1, O, 0…)")
	passgenCmd.Flags().BoolP("interactive", "i", false, "open the interactive generator")
}
