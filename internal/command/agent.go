package command

import (
	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/agent"
	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/logging"
	"github.com/koaleygroup/nethra/internal/storage"
)

type agentFlags struct {
	common *commonFlags
	once   bool
}

// newAgentCommand builds the headless discovery subcommand.
func newAgentCommand(common *commonFlags) *cobra.Command {
	flags := &agentFlags{common: common}
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Run headless network discovery",
		Long: `nethra agent runs continuous network discovery in the foreground.
It does not serve HTTP or open a control socket. Use nethra serve for a local
web UI, or point uplink at nethra hub for a central dashboard.

Discovery keeps running when the hub client is not connected.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return flags.execute(cmd)
		},
	}
	cmd.Flags().BoolVar(&flags.once, "once", false, "take one network snapshot and exit")
	cmd.AddCommand(configCommand(flags.load))
	return cmd
}

func (f *agentFlags) load(_ *cobra.Command) (config.Config, string, error) {
	return f.common.load(config.Overrides{})
}

func (f *agentFlags) execute(cmd *cobra.Command) error {
	cfg, source, err := f.load(cmd)
	if err != nil {
		return err
	}
	log, err := logging.New(cfg.App.LogLevel, cfg.App.LogFormat)
	if err != nil {
		return err
	}
	log = log.With("app", cfg.App.Name, "role", "agent")
	logStartup(log, "agent", cfg, source)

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
