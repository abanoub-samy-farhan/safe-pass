package cmd

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/abanoub-samy-farhan/safe-pass/tui"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

var themeCmd = &cobra.Command{
	Use:   "theme [name|#RRGGBB]",
	Short: "Show or change the accent color",
	Example: `  safe-pass theme            # list themes
  safe-pass theme green
  safe-pass theme '#FF8800'`,
	Args:        cobra.MaximumNArgs(1),
	Annotations: map[string]string{annNoEnv: "true"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			if err := tui.SetTheme(args[0]); err != nil {
				return failure(err.Error())
			}
			applyCLIStyles()
			if err := utils.SaveTheme(tui.CurrentTheme()); err != nil {
				return failure("Could not save the theme: " + err.Error())
			}
			success("Theme set to %s", codeStyle.Bold(true).Render(tui.CurrentTheme()))
			return nil
		}
		for _, t := range tui.Themes {
			mark := "  "
			if t.Name == tui.CurrentTheme() {
				mark = codeStyle.Render("● ")
			}
			swatch := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: t.Dark, Light: t.Light}).Render("━━━━")
			fmt.Printf("%s%s  %s\n", mark, swatch, t.Name)
		}
		fmt.Println()
		fmt.Println(hintStyle.Render("Change it with `safe-pass theme <name>`, `--theme`, SAFEPASS_THEME, or `t` in the app."))
		return nil
	},
}

func init() { rootCmd.AddCommand(themeCmd) }
