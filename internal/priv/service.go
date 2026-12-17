package priv

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Where the background service lives. It runs as root from its own copy of
// opsie, which only root can change, so it doesn't run a file your account
// could swap out.
const (
	ServiceUnit    = "opsie.service"
	ServiceFile    = "/etc/systemd/system/opsie.service"
	MCPServiceUnit = "opsie-mcp.service"
	MCPServiceFile = "/etc/systemd/system/opsie-mcp.service"
	ServiceBin     = "/usr/local/libexec/opsie/opsie"
	ServiceDir     = "/var/lib/opsie"
)

// ServiceInstalled reports whether the background service is set up.
func ServiceInstalled() bool {
	_, err := os.Stat(ServiceFile)
	return err == nil
}

// MCPServiceInstalled reports whether the MCP HTTP service is set up.
func MCPServiceInstalled() bool {
	_, err := os.Stat(MCPServiceFile)
	return err == nil
}

func serviceUnit(config, user string) string {
	return fmt.Sprintf(`# Installed by opsie. Remove it from opsie, or with:
#   sudo systemctl disable --now opsie && sudo rm %s
[Unit]
Description=opsie background checks
After=network-online.target docker.service
Wants=network-online.target

[Service]
ExecStart=%s daemon --config %s --user %s --state %s
Restart=on-failure
RestartSec=15
Nice=5
StateDirectory=opsie
StateDirectoryMode=0755

[Install]
WantedBy=multi-user.target
`, ServiceFile, ServiceBin, config, user, ServiceDir)
}

// opServiceInstall copies the running opsie, which is the one that started
// this helper, into place and (re)starts the service with it. Updating
// opsie runs it again to bring the service up to date.
func opServiceInstall(ctx context.Context, args map[string]string) (any, error) {
	a, err := findAccount(caller(args))
	if err != nil {
		return nil, err
	}
	config := filepath.Clean(args["config"])
	if !filepath.IsAbs(config) || !strings.HasPrefix(config, a.home+"/") || filepath.Base(config) != "config.toml" || strings.ContainsAny(config, " \t\n\"'\\%$") {
		return nil, fmt.Errorf("%q isn't a config file in %s's home", args["config"], a.name)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(ServiceBin), 0o755); err != nil {
		return nil, err
	}
	if err := copyFile(exe, ServiceBin, 0o755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(ServiceFile, []byte(serviceUnit(config, a.name)), 0o644); err != nil {
		return nil, err
	}
	if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
		return nil, err
	}
	if err := run(ctx, "systemctl", "enable", ServiceUnit); err != nil {
		return nil, err
	}
	return nil, run(ctx, "systemctl", "restart", ServiceUnit)
}

// opServiceRefresh updates an installed service to this opsie; it does
// nothing if neither service is installed.
func opServiceRefresh(ctx context.Context, args map[string]string) (any, error) {
	if !ServiceInstalled() && !MCPServiceInstalled() {
		return "not installed", nil
	}
	if ServiceInstalled() {
		if _, err := opServiceInstall(ctx, args); err != nil {
			return nil, err
		}
	}
	if MCPServiceInstalled() {
		if _, err := opMCPServiceInstall(ctx, args); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// opServiceRemove turns the background service off. With purge, used when
// opsie itself is being uninstalled, it also deletes the history and
// status the service kept.
func opServiceRemove(ctx context.Context, args map[string]string) (any, error) {
	_ = run(ctx, "systemctl", "disable", "--now", ServiceUnit)
	if err := os.Remove(ServiceFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if !MCPServiceInstalled() {
		if err := os.Remove(ServiceBin); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		_ = os.Remove(filepath.Dir(ServiceBin))
	}
	if args["purge"] == "1" {
		if err := os.RemoveAll(ServiceDir); err != nil {
			return nil, err
		}
	}
	return nil, run(ctx, "systemctl", "daemon-reload")
}

func mcpServiceUnit(config, user string) string {
	return fmt.Sprintf(`# Installed by opsie. Remove it with:
#   opsie mcp --remove-service
[Unit]
Description=opsie MCP server (localhost HTTP)
After=network-online.target docker.service
Wants=network-online.target

[Service]
RuntimeDirectory=opsie-mcp
RuntimeDirectoryMode=0755
# Keep the socket's folder when the service stops or restarts: a
# cloudflared container that mounts it keeps the folder it mounted, and
# a new one would leave it looking in a deleted folder.
RuntimeDirectoryPreserve=yes
ExecStart=%s mcp --http --config %s --user %s
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
`, ServiceBin, config, user)
}

func opMCPServiceInstall(ctx context.Context, args map[string]string) (any, error) {
	a, err := findAccount(caller(args))
	if err != nil {
		return nil, err
	}
	config := filepath.Clean(args["config"])
	if !filepath.IsAbs(config) || !strings.HasPrefix(config, a.home+"/") || filepath.Base(config) != "config.toml" || strings.ContainsAny(config, " \t\n\"'\\%$") {
		return nil, fmt.Errorf("%q isn't a config file in %s's home", args["config"], a.name)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(ServiceBin), 0o755); err != nil {
		return nil, err
	}
	if err := copyFile(exe, ServiceBin, 0o755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(MCPServiceFile, []byte(mcpServiceUnit(config, a.name)), 0o644); err != nil {
		return nil, err
	}
	if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
		return nil, err
	}
	if err := run(ctx, "systemctl", "enable", MCPServiceUnit); err != nil {
		return nil, err
	}
	return nil, run(ctx, "systemctl", "restart", MCPServiceUnit)
}

func opMCPServiceRemove(ctx context.Context, _ map[string]string) (any, error) {
	_ = run(ctx, "systemctl", "disable", "--now", MCPServiceUnit)
	if err := os.Remove(MCPServiceFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if !ServiceInstalled() {
		if err := os.Remove(ServiceBin); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		_ = os.Remove(filepath.Dir(ServiceBin))
	}
	return nil, run(ctx, "systemctl", "daemon-reload")
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
