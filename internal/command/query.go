package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/control"
	"github.com/koaleygroup/nethra/internal/model"
)

func (f *cliFlags) devicesCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List devices known to the local serve process",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			filter := model.DeviceFilter{}
			if f.online {
				online := true
				filter.Online = &online
			}
			resp, err := f.call(cfg, control.Request{Op: "devices", Filter: filter})
			if err != nil {
				return err
			}
			return writeDevices(cmd.OutOrStdout(), f.output, resp.Devices)
		},
	}
	cmd.Flags().BoolVar(&f.online, "online", false, "list online devices only")
	return cmd
}

func (f *cliFlags) deviceCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "device", Short: "Inspect one device"}
	cmd.AddCommand(&cobra.Command{
		Use:   "show <id>",
		Short: "Show one device",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "device", ID: args[0]})
			if err != nil {
				return err
			}
			return writeDevice(cmd.OutOrStdout(), f.output, resp.Device)
		},
	}, &cobra.Command{
		Use:   "label <id>",
		Short: "Set a display name, aliases, or group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			patch := model.Patch{}
			if cmd.Flags().Changed("name") {
				patch.DisplayName = &f.labelName
			}
			if cmd.Flags().Changed("aliases") {
				patch.Aliases = &f.labelAliases
			}
			if cmd.Flags().Changed("group") {
				patch.Group = &f.labelGroup
			}
			resp, err := f.call(cfg, control.Request{Op: "update", ID: args[0], Patch: patch})
			if err != nil {
				return err
			}
			return writeDevice(cmd.OutOrStdout(), f.output, resp.Device)
		},
	}, &cobra.Command{
		Use:   "merge <id> <into>",
		Short: "Attach one MAC to another device",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "merge", ID: args[0], Into: args[1]})
			if err != nil {
				return err
			}
			return writeDevice(cmd.OutOrStdout(), f.output, resp.Device)
		},
	}, &cobra.Command{
		Use:   "history <id>",
		Short: "Show events for one device",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "history", ID: args[0]})
			if err != nil {
				return err
			}
			return writeEvents(cmd.OutOrStdout(), f.output, resp.Events)
		},
	})
	for _, child := range cmd.Commands() {
		if child.Name() == "label" {
			child.Flags().StringVar(&f.labelName, "name", "", "display name")
			child.Flags().StringVar(&f.labelAliases, "aliases", "", "comma-separated aliases")
			child.Flags().StringVar(&f.labelGroup, "group", "", "group name")
		}
	}
	return cmd
}

func (f *cliFlags) eventsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "events",
		Short: "List recent events",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "events", Events: model.EventFilter{Type: f.eventType}})
			if err != nil {
				return err
			}
			return writeEvents(cmd.OutOrStdout(), f.output, resp.Events)
		},
	}
	cmd.Flags().StringVar(&f.eventType, "type", "", "event type filter")
	return cmd
}

func (f *cliFlags) interfacesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "interfaces",
		Short: "List interfaces recorded by the local serve process",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "interfaces"})
			if err != nil {
				return err
			}
			return writeInterfaces(cmd.OutOrStdout(), f.output, resp.Interfaces)
		},
	}
}

func (f *cliFlags) statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Query the running serve process",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, _, err := f.load(cmd)
			if err != nil {
				return err
			}
			resp, err := f.call(cfg, control.Request{Op: "status"})
			if err != nil {
				return err
			}
			if f.output == "json" {
				return writeJSON(cmd.OutOrStdout(), resp.Status)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "role: %s\nversion: %s\ndevices: %d\nonline: %d\noffline: %d\nevents: %d\ncycles: %d\n", resp.Status.Role, resp.Status.Version, resp.Status.Devices, resp.Status.Online, resp.Status.Offline, resp.Status.Events, resp.Status.Cycles)
			return err
		},
	}
}

func (f *cliFlags) refresh(cmd *cobra.Command, cfg config.Config) error {
	if _, err := f.call(cfg, control.Request{Op: "refresh"}); err != nil {
		return err
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), "refresh requested")
	return err
}

func (f *cliFlags) call(cfg config.Config, req control.Request) (control.Response, error) {
	if f.hub != "" {
		return control.CallHTTP(f.hub, f.hubToken, req)
	}
	if cfg.API.Enabled {
		return control.CallHTTP("http://"+cfg.APIAddress(), cfg.API.Token, req)
	}
	return control.Call(cfg.Control.Socket, req)
}

func writeDevices(w io.Writer, output string, devices []model.Device) error {
	if output == "json" {
		if devices == nil {
			devices = []model.Device{}
		}
		return writeJSON(w, devices)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "MAC\tSTATE\tTYPE\tIP\tHOSTNAME")
	for _, device := range devices {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", device.MAC, device.State, device.Type, strings.Join(device.IPs, ","), device.Hostname)
	}
	return tw.Flush()
}

func writeDevice(w io.Writer, output string, device *model.Device) error {
	if device == nil {
		return model.ErrNotFound
	}
	if output == "json" {
		return writeJSON(w, device)
	}
	_, err := fmt.Fprintf(w, "id: %s\nmac: %s\nhostname: %s\nname: %s\naliases: %s\ngroup: %s\nvendor: %s\ntype: %s\nconfidence: %.2f\nstate: %s\nonline: %t\nips: %s\n",
		device.ID, device.MAC, device.Hostname, device.DisplayName, strings.Join(device.Aliases, ","), device.Group, device.Vendor, device.Type, device.Confidence, device.State, device.Online, strings.Join(device.IPs, ","))
	return err
}

func writeEvents(w io.Writer, output string, events []model.Event) error {
	if output == "json" {
		if events == nil {
			events = []model.Event{}
		}
		return writeJSON(w, events)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TIME\tTYPE\tDEVICE")
	for _, event := range events {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", event.Timestamp.Format(timeLayout), event.Type, event.DeviceID)
	}
	return tw.Flush()
}

func writeInterfaces(w io.Writer, output string, ifaces []model.Interface) error {
	if output == "json" {
		if ifaces == nil {
			ifaces = []model.Interface{}
		}
		return writeJSON(w, ifaces)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tMAC\tACTIVE")
	for _, iface := range ifaces {
		fmt.Fprintf(tw, "%s\t%s\t%t\n", iface.Name, iface.MAC, iface.Active)
	}
	return tw.Flush()
}

func writeJSON(w io.Writer, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(encoded, '\n'))
	return err
}

const timeLayout = "2006-01-02T15:04:05Z"
