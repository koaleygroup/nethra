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
// scan prints one or more snapshots from this machine. Query commands will
// talk to a running daemon through the control socket or HTTP.
func NewCLI() *cobra.Command {
	flags := &cliFlags{}
	cmd := &cobra.Command{
		Use:   "nethra",
		Short: "Scan this machine or query a Nethra daemon",
		Long: `nethra prints discovery snapshots for this machine, and queries a running nethrad.
Queries use the HTTP listener when api.enabled is on and the local control socket when it is off.

Scan output goes to the console. One run prints one snapshot, or several when --repeat is set.
nethra scan --daemon asks the running daemon to refresh instead of scanning locally.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	bindCommon(cmd, &flags.common)
	cmd.PersistentFlags().StringVar(&flags.output, "output", "text", "output format: text or json")
	cmd.PersistentFlags().StringVar(&flags.hub, "hub", "", "query nethra-hub at this base URL instead of the local daemon")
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
	scan.Flags().BoolVar(&flags.daemon, "daemon", false, "ask the running daemon to refresh")

	cmd.AddCommand(scan, flags.devicesCommand(), flags.deviceCommand(), flags.eventsCommand(), flags.interfacesCommand(), flags.statusCommand(), configCommand(flags.load), versionCommand("nethra"))
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethra {{ .Version }}\n")
	prepare(cmd)
	return cmd
}

func (f *cliFlags) load(_ *cobra.Command) (config.Config, string, error) {
	return f.common.load(config.Overrides{})
}
