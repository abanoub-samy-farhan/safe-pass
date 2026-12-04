package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// ConfigDirName is the directory (under ~/.config) holding the env file and backups.
const ConfigDirName = "safe-pass"

// UserHome returns the home directory of the real user, even under sudo.
func UserHome() (string, error) {
	if os.Getuid() == 0 {
		if name := os.Getenv("SUDO_USER"); name != "" {
			u, err := user.Lookup(name)
			if err != nil {
				return "", err
			}
			return u.HomeDir, nil
		}
	}
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// ConfigDir returns ~/.config/safe-pass for the real user.
func ConfigDir() (string, error) {
	home, err := UserHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", ConfigDirName), nil
}

// EnvFile returns the path of the env file.
func EnvFile() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".env"), nil
}

// LoadEnv loads the env file into the process environment.
func LoadEnv() error {
	path, err := EnvFile()
	if err != nil {
		return err
	}
	if err := godotenv.Load(path); err != nil {
		return fmt.Errorf("could not load %s: %w", path, err)
	}
	return nil
}

// EnsureEnv creates the env file (random AES-256 key + backup dir) if it does
// not exist yet. When running under sudo the files are handed to SUDO_USER.
// It reports whether a new file was created.
func EnsureEnv() (bool, error) {
	dir, err := ConfigDir()
	if err != nil {
		return false, err
	}
	envPath := filepath.Join(dir, ".env")
	backupDir := filepath.Join(dir, "backups")

	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return false, err
	}
	created := false
	if _, err := os.Stat(envPath); os.IsNotExist(err) {
		buf := make([]byte, 16) // 32 hex chars -> AES-256 key
		if _, err := rand.Read(buf); err != nil {
			return false, err
		}
		content := fmt.Sprintf("KEY=%s\nBACKUP=%s\n", hex.EncodeToString(buf), backupDir)
		if err := os.WriteFile(envPath, []byte(content), 0o400); err != nil {
			return false, err
		}
		created = true
	} else if err != nil {
		return false, err
	}

	if os.Getuid() == 0 {
		if name := os.Getenv("SUDO_USER"); name != "" {
			if u, err := user.Lookup(name); err == nil {
				uid, _ := strconv.Atoi(u.Uid)
				gid, _ := strconv.Atoi(u.Gid)
				for _, p := range []string{filepath.Dir(dir), dir, backupDir, envPath} {
					_ = os.Lchown(p, uid, gid)
				}
			}
		}
	}
	return created, nil
}

// BackupDir returns the configured backup directory.
func BackupDir() string {
	if dir := os.Getenv("BACKUP"); dir != "" {
		return dir
	}
	dir, err := ConfigDir()
	if err != nil {
		return "."
	}
	return filepath.Join(dir, "backups")
}

// themeFile stores the theme picked inside the app.
func themeFile() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "theme"), nil
}

// LoadTheme returns the theme to use: SAFEPASS_THEME wins over the saved one.
func LoadTheme() string {
	if t := os.Getenv("SAFEPASS_THEME"); t != "" {
		return t
	}
	path, err := themeFile()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SaveTheme remembers the theme for next time.
func SaveTheme(name string) error {
	path, err := themeFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(name+"\n"), 0o600)
}
