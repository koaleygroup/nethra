package command

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/hub"
	"github.com/koaleygroup/nethra/internal/logging"
	"github.com/koaleygroup/nethra/internal/version"
)

// NewHubCommand builds the nethra-hub command line.
func NewHubCommand() *cobra.Command {
	flags := &commonFlags{}
	cmd := &cobra.Command{
		Use:   "nethra-hub",
		Short: "Collect inventories from Nethra agents",
		Long: `nethra-hub stores a copy of each agent's devices and events.
Agents keep their own database and keep discovering while the hub is unreachable.
Provision agents in the admin UI and mint push-only API keys for uplink.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, source, err := flags.load(config.Overrides{})
			if err != nil {
				return err
			}
			log, err := logging.New(cfg.App.LogLevel, cfg.App.LogFormat)
			if err != nil {
				return err
			}
			driver := cfg.Hub.Driver
			dsn := cfg.Hub.Path
			if driver == "postgres" || driver == "pgx" {
				if cfg.Hub.DSN == "" {
					return errors.New("hub.dsn is required when hub.driver is postgres")
				}
				driver = "pgx"
				dsn = cfg.Hub.DSN
			}
			db, err := hub.OpenDriver(driver, dsn)
			if err != nil {
				return err
			}
			defer db.Close()
			n, err := db.UserCount()
			if err != nil {
				return err
			}
			if n == 0 {
				if cfg.Hub.BootstrapUser == "" || cfg.Hub.BootstrapPassword == "" {
					return errors.New("hub has no users; set hub.bootstrap_user and hub.bootstrap_password")
				}
				if err := db.BootstrapAdmin(cfg.Hub.BootstrapUser, cfg.Hub.BootstrapPassword); err != nil {
					return err
				}
				log.Info("bootstrap admin created", "username", cfg.Hub.BootstrapUser)
			}
			addr := net.JoinHostPort(cfg.Hub.Host, strconv.Itoa(cfg.Hub.Port))
			log.Info("starting", "version", version.Version, "config", source, "addr", addr)
			server := &http.Server{
				Addr:              addr,
				Handler:           hub.Handler(db),
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       30 * time.Second,
				IdleTimeout:       60 * time.Second,
			}
			ctx, cancel := notifyContext()
			defer cancel()
			errCh := make(chan error, 1)
			go func() { errCh <- server.ListenAndServe() }()
			select {
			case <-ctx.Done():
				shutdown, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				_ = server.Shutdown(shutdown)
				return nil
			case err := <-errCh:
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				return err
			}
		},
	}
	bindCommon(cmd, flags)
	cmd.AddCommand(versionCommand("nethra-hub"))
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethra-hub {{ .Version }}\n")
	prepare(cmd)
	return cmd
}
