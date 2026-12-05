package command

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/version"
)

type cliFlags struct {
	common       commonFlags
	repeat       int
	interval     time.Duration
	output       string
	daemon       bool
	online       bool
	eventType    string
	hub          string
	hubToken     string
	labelName    string
	labelAliases string
	labelGroup   string
}

// NewCLI builds the nethra command line.
// Query and scan commands talk to a running serve process or a hub.
// Long-running modes are agent (headless), hub (collector), and serve (local UI).
func NewCLI() *cobra.Command {
	flags := &cliFlags{}
	cmd := &cobra.Command{
		Use:   "nethra",
		Short: "Network discovery, local UI, hub, and CLI",
		Long: `nethra discovers devices on the local network and tracks their presence.

Long-running modes:
  nethra agent   headless discovery (optional uplink to a hub)
  nethra hub     multi-agent collector and dashboard
  nethra serve   discovery plus a local web UI (loopback needs no token)

CLI commands print a local scan or query a running serve process / hub.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	bindCommon(cmd, &flags.common)
	cmd.PersistentFlags().StringVar(&flags.output, "output", "text", "output format: text or json")
	cmd.PersistentFlags().StringVar(&flags.hub, "hub", "", "query nethra hub at this base URL instead of the local serve process")
	cmd.PersistentFlags().StringVar(&flags.hubToken, "hub-token", "", "bearer token for --hub")

	scan := &cobra.Command{
		Use:   "scan",
		Short: "Print interfaces and subnets on this machine",
		Args:  cobra.NoArgs,
		Example: `  nethra scan
  nethra scan --repeat 2 --interval 30s
  nethra scan --output json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := flags.load(cmd)
			if err != nil {
				return err
			}
			ctx, cancel := notifyContext()
			defer cancel()
			if flags.daemon {
				return flags.refresh(cmd, cfg)
			}
			return runScan(ctx, cfg, flags.repeat, flags.interval, flags.output, cmd.OutOrStdout())
		},
	}
	scan.Flags().IntVar(&flags.repeat, "repeat", 1, "number of snapshots to print")
	scan.Flags().DurationVar(&flags.interval, "interval", 0, "pause between snapshots when repeat is greater than 1")
	scan.Flags().BoolVar(&flags.daemon, "daemon", false, "ask the running serve process to refresh")

	cmd.AddCommand(
		scan,
		flags.devicesCommand(),
		flags.deviceCommand(),
		flags.eventsCommand(),
		flags.interfacesCommand(),
		flags.statusCommand(),
		newAgentCommand(&flags.common),
		newHubCommand(&flags.common),
		newServeCommand(&flags.common),
		configCommand(flags.load),
		versionCommand("nethra"),
	)
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethra {{ .Version }}\n")
	prepare(cmd)
	return cmd
}

func (f *cliFlags) load(_ *cobra.Command) (config.Config, string, error) {
	return f.common.load(config.Overrides{})
}
