package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/abanoub-samy-farhan/safe-pass/client"
	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/tui"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

// annotation keys controlling the pre-run checks
const (
	annNoEnv  = "no-env"  // command does not need the env file
	annNoAuth = "no-auth" // command does not need the master password
)

// CLI output styles follow the active theme (see applyCLIStyles).
var (
	okStyle, errStyle, hintStyle, codeStyle lipgloss.Style
	boldStyle                               = lipgloss.NewStyle().Bold(true)
)

func applyCLIStyles() {
	okStyle = tui.AccentStyle().Bold(true)
	errStyle = tui.DangerStyle().Bold(true)
	hintStyle = tui.MutedStyle()
	codeStyle = tui.AccentStyle()
}

// setupTheme applies --theme, then SAFEPASS_THEME, then the saved theme.
func setupTheme(cmd *cobra.Command) {
	_ = utils.LoadEnv() // SAFEPASS_THEME may live in the .env file
	spec, _ := cmd.Flags().GetString("theme")
	if spec == "" {
		spec = utils.LoadTheme()
	}
	if err := tui.SetTheme(spec); err != nil {
		_ = tui.SetTheme("")
		fmt.Fprintln(os.Stderr, tui.MutedStyle().Render("! "+err.Error()+", using cyan"))
	}
	applyCLIStyles()
}

// errSilent signals that the error was already printed.
var errSilent = errors.New("")

func success(format string, a ...any) {
	fmt.Println(okStyle.Render("✓ ") + fmt.Sprintf(format, a...))
}

func failure(msg string, hints ...string) error {
	fmt.Fprintln(os.Stderr, errStyle.Render("✗ ")+msg)
	for _, h := range hints {
		fmt.Fprintln(os.Stderr, "  "+hintStyle.Render(h))
	}
	return errSilent
}

// the vault handle shared by every sub-command
var vault *store.Store

var rootCmd = &cobra.Command{
	Use:   "safe-pass",
	Short: "A local, encrypted vault for passwords, keys and tokens",
	Long: `safe-pass keeps passwords, API keys and tokens AES-256 encrypted in a local
Redis/Valkey database, behind a master password.

Run it without arguments for the interactive interface.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func isTTY() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

func preRun(cmd *cobra.Command, args []string) error {
	setupTheme(cmd)
	isCompletion := cmd.Name() == "completion" || (cmd.HasParent() && cmd.Parent().Name() == "completion")
	if cmd.Annotations[annNoEnv] == "true" || isCompletion || cmd.Name() == "help" ||
		cmd.Name() == cobra.ShellCompRequestCmd || cmd.Name() == cobra.ShellCompNoDescRequestCmd {
		return nil
	}
	// the interactive root command shows its own animated lock screen
	return openVault(cmd != rootCmd && cmd.Annotations[annNoAuth] != "true")
}

// openVault loads the config, checks the database and, when auth is true,
// makes sure the vault is unlocked (asking for the master password if needed).
func openVault(auth bool) error {
	if vault != nil && !auth {
		return nil
	}
	if vault == nil {
		if err := utils.LoadEnv(); err != nil {
			return failure("safe-pass is not configured yet.",
				"Run "+codeStyle.Render("sudo safe-pass init")+" to create your key and master password.")
		}
		vault = store.Open()
	}
	ctx := context.Background()
	if err := vault.Ping(ctx); err != nil {
		return failure(fmt.Sprintf("Cannot reach the database at %s.", client.Addr()),
			"Is Redis/Valkey running? On Arch Linux:",
			codeStyle.Render("  sudo pacman -S valkey && sudo systemctl enable --now valkey"),
			"On Debian/Ubuntu: "+codeStyle.Render("sudo bash setup_redis.sh"))
	}
	if ok, err := vault.HasMaster(ctx); err != nil || !ok {
		return failure("No master password is configured.",
			"Run "+codeStyle.Render("sudo safe-pass init")+" first.")
	}
	if !auth || vault.SessionActive(ctx) {
		return nil
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) && !term.IsTerminal(int(os.Stderr.Fd())) {
		return failure("The vault is locked and there is no terminal to ask for the master password.",
			"Unlock it first, e.g. by running "+codeStyle.Render("safe-pass list")+".")
	}
	ok, err := tui.Unlock(vault)
	if err != nil {
		return failure(err.Error())
	}
	if !ok {
		return errSilent
	}
	return nil
}

// runTUI starts the full screen interface. Sub-commands have already
// authenticated in preRun, so they skip the lock screen.
func runTUI(cmd *cobra.Command, opts tui.Options) error {
	if cmd != rootCmd {
		opts.Unlocked, opts.NoSplash = true, true
	}
	if !isTTY() {
		return failure("The interactive interface needs a terminal.")
	}
	res, err := tui.Run(vault, opts)
	if err != nil {
		return failure(err.Error())
	}
	if res.Message != "" {
		fmt.Println(res.Message)
	}
	return nil
}

// Execute runs the CLI.
func Execute() {
	err := rootCmd.Execute()
	if vault != nil {
		vault.Close()
	}
	if err != nil {
		if !errors.Is(err, errSilent) {
			fmt.Fprintln(os.Stderr, errStyle.Render("✗ ")+err.Error())
		}
		os.Exit(1)
	}
}

func init() {
	applyCLIStyles()
	rootCmd.PersistentFlags().String("theme", "", "accent color: "+strings.Join(tui.ThemeNames(), ", ")+" or #RRGGBB")
	rootCmd.PersistentPreRunE = preRun
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runTUI(cmd, tui.Options{})
	}
}
