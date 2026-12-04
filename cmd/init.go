package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/abanoub-samy-farhan/safe-pass/client"
	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/tui"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

var initCmd = &cobra.Command{
	Use:         "init",
	Short:       "Set up the encryption key and the master password (run with sudo)",
	Annotations: map[string]string{annNoEnv: "true"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if os.Getuid() != 0 || os.Getenv("SUDO_USER") == "" {
			return failure("init must be run through sudo.", "Run "+codeStyle.Render("sudo safe-pass init"))
		}

		created, err := utils.EnsureEnv()
		if err != nil {
			return failure("Could not create the config: " + err.Error())
		}
		envPath, _ := utils.EnvFile()
		if created {
			success("Created encryption key in %s", codeStyle.Render(envPath))
		} else {
			fmt.Println(hintStyle.Render("• Using existing key in " + envPath))
		}
		if err := utils.LoadEnv(); err != nil {
			return failure(err.Error())
		}

		st := store.Open()
		defer st.Close()
		ctx := context.Background()
		if err := st.Ping(ctx); err != nil {
			return failure(fmt.Sprintf("Cannot reach Redis/Valkey at %s.", client.Addr()),
				"On Arch Linux: "+codeStyle.Render("sudo pacman -S valkey && sudo systemctl enable --now valkey"),
				"On Debian/Ubuntu: "+codeStyle.Render("sudo bash setup_redis.sh"))
		}

		if has, _ := st.HasMaster(ctx); has {
			yes, err := tui.Confirm("Replace master password?",
				"A master password is already set. Your stored secrets stay intact.", true)
			if err != nil || !yes {
				fmt.Println(hintStyle.Render("Master password unchanged."))
				return nil
			}
		}

		pw, err := tui.NewMasterPassword()
		if errors.Is(err, tui.ErrCancelled) {
			fmt.Println(hintStyle.Render("Setup cancelled."))
			return nil
		}
		if err != nil {
			return failure(err.Error())
		}
		if err := st.SetMaster(ctx, pw); err != nil {
			return failure(err.Error())
		}
		_ = st.EndSession(ctx)
		success("All set! Run %s to open your vault.", codeStyle.Render("safe-pass"))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}
