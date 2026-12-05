package command

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/agent"
	"github.com/koaleygroup/nethra/internal/api"
	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/control"
	"github.com/koaleygroup/nethra/internal/daemon"
	"github.com/koaleygroup/nethra/internal/logging"
	"github.com/koaleygroup/nethra/internal/storage"
	"github.com/koaleygroup/nethra/internal/version"
)

type serveFlags struct {
	common  *commonFlags
	pidFile string
	http    string
	once    bool
}

// newServeCommand builds the local discovery + web UI subcommand.
func newServeCommand(common *commonFlags) *cobra.Command {
	flags := &serveFlags{common: common}
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run discovery with a local web UI",
		Long: `nethra serve runs continuous network discovery and serves the admin UI.
HTTP is on by default and binds to api.host (127.0.0.1 by default). Loopback
binds need no token; a non-loopback bind requires api.token.

Supervise it with systemd. Use nethra agent for headless discovery, or
nethra hub to collect inventories from many agents.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return flags.execute(cmd)
		},
	}
	flags.bind(cmd)
	cmd.Flags().BoolVar(&flags.once, "once", false, "take one network snapshot and exit")
	cmd.AddCommand(flags.stopCommand(), flags.statusCommand(), flags.backupCommand(), configCommand(flags.load))
	return cmd
}

func (f *serveFlags) bind(cmd *cobra.Command) {
	cmd.PersistentFlags().StringVar(&f.pidFile, "pid-file", "", "override daemon.pid_file")
	cmd.PersistentFlags().StringVar(&f.http, "http", "", "override api.enabled (true or false; serve defaults to true)")
}

func (f *serveFlags) load(cmd *cobra.Command) (config.Config, string, error) {
	httpEnabled := true
	if f.http != "" {
		parsed, err := optionalBool("--http", f.http)
		if err != nil {
			return config.Config{}, "", err
		}
		if parsed != nil {
			httpEnabled = *parsed
		}
	}
	ov := config.Overrides{APIEnabled: &httpEnabled}
	if cmd.Flags().Changed("pid-file") {
		ov.PidFile = &f.pidFile
	}
	return f.common.load(ov)
}

func (f *serveFlags) execute(cmd *cobra.Command) error {
	cfg, source, err := f.load(cmd)
	if err != nil {
		return err
	}
	log, err := logging.New(cfg.App.LogLevel, cfg.App.LogFormat)
	if err != nil {
		return err
	}
	log = log.With("app", cfg.App.Name, "role", "serve")
	logStartup(log, "serve", cfg, source)
	release, err := daemon.Acquire(cfg.Daemon.PidFile)
	if err != nil {
		return err
	}
	defer release()
	log.Info("pid file", "path", cfg.Daemon.PidFile, "pid", os.Getpid())

	store, err := storage.Open(cfg.Storage.Path)
	if err != nil {
		return err
	}
	defer store.Close()
	log.Info("database", "path", store.Path())

	ctx, cancel := notifyContext()
	defer cancel()
	eng, err := newEngine(log, cfg, store)
	if err != nil {
		return err
	}
	inv := &control.Inventory{
		DB: store, Role: "serve", Version: version.Version, OnRefresh: eng.Refresh,
		Counters: eng.Counters,
		Queue: func() int64 {
			if eng.Discovery == nil || eng.Discovery.Bus == nil {
				return 0
			}
			return int64(eng.Discovery.Bus.Dropped())
		},
	}
	eng.Services = append(eng.Services, agent.Service{
		Name: "control",
		Run:  (&control.Socket{Path: cfg.Control.Socket, Querier: inv}).Serve,
	})
	if cfg.API.Enabled {
		eng.Services = append(eng.Services, agent.Service{
			Name: "http",
			Run: (&api.HTTP{
				Addr: cfg.APIAddress(), Token: cfg.API.Token,
				RequireToken: !config.LoopbackHost(cfg.API.Host),
				Querier:      inv, Bus: eng.Events, Counters: eng.Counters,
			}).Serve,
		})
	}
	startNotify(ctx, log, cfg, eng.Events)
	if f.once {
		snap, err := eng.Once(ctx)
		if err != nil {
			return err
		}
		agent.LogSnapshot(log, snap)
		return nil
	}
	return eng.Watch(ctx)
}

func (f *serveFlags) backupCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "backup <dest>",
		Short: "Copy the inventory database while it is in use",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			store, err := storage.Open(cfg.Storage.Path)
			if err != nil {
				return err
			}
			defer store.Close()
			if err := store.Backup(args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "backup: %s\n", args[0])
			return err
		},
	}
}

func (f *serveFlags) stopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Signal the serve process recorded in the pid file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			pid, err := daemon.SignalStop(cfg.Daemon.PidFile)
			if errors.Is(err, daemon.ErrNotRunning) {
				fmt.Fprintln(cmd.OutOrStdout(), "nethra serve is not running")
				return &ExitError{Code: 1}
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sent stop signal to nethra serve (pid %d)\n", pid)
			return nil
		},
	}
}

func (f *serveFlags) statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report whether the serve pid is running",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			pid, running, err := daemon.Status(cfg.Daemon.PidFile)
			if err != nil {
				return err
			}
			if !running {
				fmt.Fprintln(cmd.OutOrStdout(), "nethra serve is stopped")
				return &ExitError{Code: 1}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "nethra serve is running (pid %d)\n", pid)
			return nil
		},
	}
}
