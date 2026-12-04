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

type daemonFlags struct {
	common  commonFlags
	pidFile string
	http    string
	once    bool
}

// NewDaemonCommand builds the nethrad command line.
func NewDaemonCommand() *cobra.Command {
	flags := &daemonFlags{}
	cmd := &cobra.Command{
		Use:   "nethrad",
		Short: "Run the Nethra daemon",
		Long: `nethrad runs continuous network discovery in the foreground.
Supervise it with systemd. The HTTP listener stays off unless api.enabled or --http turns it on.

Discovery keeps running when HTTP is disabled and when the hub client is not connected.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return flags.execute(cmd)
		},
	}
	flags.bind(cmd)
	cmd.Flags().BoolVar(&flags.once, "once", false, "take one network snapshot and exit")

	run := &cobra.Command{
		Use:   "run",
		Short: "Run the daemon in the foreground",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return flags.execute(cmd)
		},
	}
	run.Flags().BoolVar(&flags.once, "once", false, "take one network snapshot and exit")

	cmd.AddCommand(run, flags.stopCommand(), flags.statusCommand(), flags.backupCommand(), configCommand(flags.load), versionCommand("nethrad"))
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethrad {{ .Version }}\n")
	prepare(cmd)
	return cmd
}

func (f *daemonFlags) bind(cmd *cobra.Command) {
	bindCommon(cmd, &f.common)
	cmd.PersistentFlags().StringVar(&f.pidFile, "pid-file", "", "override daemon.pid_file")
	cmd.PersistentFlags().StringVar(&f.http, "http", "", "override api.enabled (true or false)")
}

func (f *daemonFlags) load(cmd *cobra.Command) (config.Config, string, error) {
	httpEnabled, err := optionalBool("--http", f.http)
	if err != nil {
		return config.Config{}, "", err
	}
	ov := config.Overrides{APIEnabled: httpEnabled}
	if cmd.Flags().Changed("pid-file") {
		ov.PidFile = &f.pidFile
	}
	return f.common.load(ov)
}

func (f *daemonFlags) execute(cmd *cobra.Command) error {
	cfg, source, err := f.load(cmd)
	if err != nil {
		return err
	}
	log, err := logging.New(cfg.App.LogLevel, cfg.App.LogFormat)
	if err != nil {
		return err
	}
	log = log.With("app", cfg.App.Name, "role", "daemon")
	logStartup(log, "daemon", cfg, source)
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
		DB: store, Role: "daemon", Version: version.Version, OnRefresh: eng.Refresh,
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

func (f *daemonFlags) backupCommand() *cobra.Command {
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

func (f *daemonFlags) stopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Signal the daemon recorded in the pid file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			pid, err := daemon.SignalStop(cfg.Daemon.PidFile)
			if errors.Is(err, daemon.ErrNotRunning) {
				fmt.Fprintln(cmd.OutOrStdout(), "nethrad is not running")
				return &ExitError{Code: 1}
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sent stop signal to nethrad (pid %d)\n", pid)
			return nil
		},
	}
}

func (f *daemonFlags) statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report whether the daemon pid is running",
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
				fmt.Fprintln(cmd.OutOrStdout(), "nethrad is stopped")
				return &ExitError{Code: 1}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "nethrad is running (pid %d)\n", pid)
			return nil
		},
	}
}
