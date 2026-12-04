package command

import (
	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/agent"
	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/logging"
	"github.com/koaleygroup/nethra/internal/storage"
	"github.com/koaleygroup/nethra/internal/version"
)

type agentFlags struct {
	common commonFlags
	once   bool
}

// NewAgentCommand builds the nethra-agent command line.
// The agent discovers continuously and does not serve HTTP.
func NewAgentCommand() *cobra.Command {
	flags := &agentFlags{}
	cmd := &cobra.Command{
		Use:   "nethra-agent",
		Short: "Run the headless Nethra agent",
		Long: `nethra-agent runs continuous network discovery in the foreground.
It does not serve HTTP. Use nethrad when you want a pid file and an optional HTTP listener.

Discovery keeps running when the hub client is not connected.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return flags.execute(cmd)
		},
	}
	bindCommon(cmd, &flags.common)
	cmd.Flags().BoolVar(&flags.once, "once", false, "take one network snapshot and exit")
	cmd.AddCommand(configCommand(flags.load), versionCommand("nethra-agent"))
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethra-agent {{ .Version }}\n")
	prepare(cmd)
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
