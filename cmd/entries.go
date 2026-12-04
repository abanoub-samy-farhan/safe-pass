package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/tui"
)

func addEntryFlags(c *cobra.Command) {
	c.Flags().StringP("category", "c", "passwords", "category of the secret")
	c.Flags().StringP("domain", "d", "default", "domain (where the secret is used)")
	c.Flags().StringP("tag", "t", "default", "tag (which account)")
}

func entryFromFlags(c *cobra.Command) store.Entry {
	cat, _ := c.Flags().GetString("category")
	dom, _ := c.Flags().GetString("domain")
	tag, _ := c.Flags().GetString("tag")
	return store.Entry{Category: strings.TrimSpace(cat), Domain: strings.TrimSpace(dom), Tag: strings.TrimSpace(tag)}
}

func anyEntryFlag(c *cobra.Command) bool {
	return c.Flags().Changed("category") || c.Flags().Changed("domain") || c.Flags().Changed("tag")
}

func label(e store.Entry) string {
	return boldStyle.Render(e.Domain+":"+e.Tag) + hintStyle.Render(" ("+e.Category+")")
}

// readSecretArg returns the secret from args, or from piped stdin.
func readSecretArg(args []string) (string, bool, error) {
	if len(args) > 0 {
		return args[0], true, nil
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		return "", false, nil
	}
	r := bufio.NewReader(os.Stdin)
	data, err := io.ReadAll(io.LimitReader(r, 1<<16))
	if err != nil {
		return "", false, err
	}
	s := strings.TrimRight(string(data), "\r\n")
	return s, s != "", nil
}

// ---------------------------------------------------------------- add

var addCmd = &cobra.Command{
	Use:   "add [secret] [-c category] [-d domain] [-t tag]",
	Short: "Add a password, key or token (opens a form when no secret is given)",
	Example: `  safe-pass add                                   # interactive form
  safe-pass add 's3cr3t' -c passwords -d github -t work
  safe-pass passgen -l 24 -s -n | safe-pass add -d github -t work`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		secret, ok, err := readSecretArg(args)
		if err != nil {
			return failure(err.Error())
		}
		if !ok {
			return runTUI(cmd, tui.Options{Start: tui.ScreenForm})
		}
		e := entryFromFlags(cmd)
		if err := e.Validate(); err != nil {
			return failure(err.Error(), "Names cannot be empty or contain '-' or ':'.")
		}
		ctx := context.Background()
		exists, err := vault.Exists(ctx, e)
		if err != nil {
			return failure(err.Error())
		}
		if exists {
			yes, err := tui.Confirm("Replace existing secret?",
				e.Domain+":"+e.Tag+" already exists in "+e.Category+".", true)
			if err != nil || !yes {
				fmt.Println(hintStyle.Render("Nothing changed."))
				return nil
			}
		}
		if err := vault.Put(ctx, e, secret); err != nil {
			return failure(err.Error())
		}
		success("Saved %s", label(e))
		return nil
	},
}

// ---------------------------------------------------------------- show

var showCmd = &cobra.Command{
	Use:   "show [-c category] [-d domain] [-t tag]",
	Short: "Copy a secret to the clipboard (interactive picker without flags)",
	Example: `  safe-pass show                       # browse & pick
  safe-pass show -d github -t work     # copy directly
  safe-pass show -d github -t work --print`,
	RunE: func(cmd *cobra.Command, args []string) error {
		print, _ := cmd.Flags().GetBool("print")
		if !anyEntryFlag(cmd) {
			if print {
				return failure("--print needs -d/-t (and optionally -c) to pick the entry.")
			}
			return runTUI(cmd, tui.Options{ExitOnCopy: true})
		}
		e := entryFromFlags(cmd)
		secret, err := vault.Get(context.Background(), e)
		if errors.Is(err, store.ErrNotFound) {
			return failure("No secret found for "+label(e), "Run "+codeStyle.Render("safe-pass list")+" to see what is stored.")
		}
		if err != nil {
			return failure(err.Error())
		}
		if print {
			fmt.Println(secret)
			return nil
		}
		if err := clipboard.WriteAll(secret); err != nil {
			return failure("Could not access the clipboard.",
				"Install "+codeStyle.Render("wl-clipboard")+" (Wayland) or "+codeStyle.Render("xclip")+" (X11):",
				codeStyle.Render("  sudo pacman -S wl-clipboard xclip"))
		}
		success("Copied %s to your clipboard", label(e))
		return nil
	},
}

// ---------------------------------------------------------------- list

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List stored entries (never prints secrets)",
	RunE: func(cmd *cobra.Command, args []string) error {
		entries, err := vault.List(context.Background())
		if err != nil {
			return failure(err.Error())
		}
		if len(entries) == 0 {
			fmt.Println(hintStyle.Render("The vault is empty. Add something with ") + codeStyle.Render("safe-pass add"))
			return nil
		}
		cur := ""
		for _, e := range entries {
			if e.Category != cur {
				if cur != "" {
					fmt.Println()
				}
				cur = e.Category
				fmt.Println(codeStyle.Bold(true).Render("◆ " + cur))
			}
			fmt.Println("  " + boldStyle.Render(e.Domain) + hintStyle.Render(":"+e.Tag))
		}
		return nil
	},
}

// ---------------------------------------------------------------- edit

var editCmd = &cobra.Command{
	Use:   "edit [new-secret] -c <category> -d <domain> -t <tag>",
	Short: "Change a stored secret (interactive without arguments)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		secret, ok, err := readSecretArg(args)
		if err != nil {
			return failure(err.Error())
		}
		if !ok {
			return runTUI(cmd, tui.Options{})
		}
		e := entryFromFlags(cmd)
		ctx := context.Background()
		exists, err := vault.Exists(ctx, e)
		if err != nil {
			return failure(err.Error())
		}
		if !exists {
			return failure("No secret found for "+label(e), "Run "+codeStyle.Render("safe-pass list")+" to see what is stored.")
		}
		yes, err := tui.Confirm("Update secret?", "Replace the secret of "+e.Domain+":"+e.Tag+"?", false)
		if err != nil || !yes {
			fmt.Println(hintStyle.Render("Nothing changed."))
			return nil
		}
		if err := vault.Put(ctx, e, secret); err != nil {
			return failure(err.Error())
		}
		success("Updated %s", label(e))
		return nil
	},
}

// ---------------------------------------------------------------- delete

var deleteCmd = &cobra.Command{
	Use:     "delete -c <category> -d <domain> -t <tag>",
	Aliases: []string{"rm"},
	Short:   "Delete a secret (interactive without flags)",
	Long:    "Delete a password, key or token. Take care: this cannot be undone.",
	Example: "  safe-pass delete -c passwords -d google -t work",
	RunE: func(cmd *cobra.Command, args []string) error {
		if !anyEntryFlag(cmd) && isTTY() {
			return runTUI(cmd, tui.Options{})
		}
		e := entryFromFlags(cmd)
		ctx := context.Background()
		exists, err := vault.Exists(ctx, e)
		if err != nil {
			return failure(err.Error())
		}
		if !exists {
			return failure("No secret found for " + label(e))
		}
		force, _ := cmd.Flags().GetBool("yes")
		if !force {
			yes, err := tui.Confirm("Delete secret?", "Permanently delete "+e.Domain+":"+e.Tag+" from "+e.Category+"?", true)
			if err != nil || !yes {
				fmt.Println(hintStyle.Render("Nothing deleted."))
				return nil
			}
		}
		if _, err := vault.Delete(ctx, e); err != nil {
			return failure(err.Error())
		}
		success("Deleted %s", label(e))
		return nil
	},
}

func init() {
	for _, c := range []*cobra.Command{addCmd, showCmd, editCmd, deleteCmd} {
		addEntryFlags(c)
	}
	showCmd.Flags().BoolP("print", "p", false, "print the secret to stdout instead of copying it")
	deleteCmd.Flags().BoolP("yes", "y", false, "do not ask for confirmation")
	rootCmd.AddCommand(addCmd, showCmd, listCmd, editCmd, deleteCmd)
}
