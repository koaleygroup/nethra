package command

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/version"
)

type cliFlags struct {
	common   commonFlags
	repeat   int
	interval time.Duration
	output   string
}

// NewCLI builds the nethra command line.
// scan prints one or more snapshots from this machine. Query commands will
// talk to a running daemon through the control socket or HTTP.
func NewCLI() *cobra.Command {
	flags := &cliFlags{}
	cmd := &cobra.Command{
		Use:   "nethra",
		Short: "Scan this machine or query a Nethra daemon",
		Long: `nethra prints discovery snapshots for this machine.
A later build will also query a running nethrad, through its HTTP listener when that is on and through the local control socket when HTTP is off.

Scan output goes to the console. One run prints one snapshot, or several when --repeat is set.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	bindCommon(cmd, &flags.common)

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
			return runScan(ctx, cfg, flags.repeat, flags.interval, flags.output, cmd.OutOrStdout())
		},
	}
	scan.Flags().IntVar(&flags.repeat, "repeat", 1, "number of snapshots to print")
	scan.Flags().DurationVar(&flags.interval, "interval", 0, "pause between snapshots when repeat is greater than 1")
	scan.Flags().StringVar(&flags.output, "output", "text", "output format: text or json")

	cmd.AddCommand(scan, configCommand(flags.load), versionCommand("nethra"))
	cmd.Version = version.Version
	cmd.SetVersionTemplate("nethra {{ .Version }}\n")
	prepare(cmd)
	return cmd
}

func (f *cliFlags) load(_ *cobra.Command) (config.Config, string, error) {
	return f.common.load(config.Overrides{})
}
