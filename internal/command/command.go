// Package command builds the nethra, nethra-agent, and nethrad command lines.
package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/koaleygroup/nethra/internal/agent"
	"github.com/koaleygroup/nethra/internal/classifier"
	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/discovery"
	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/metrics"
	"github.com/koaleygroup/nethra/internal/network"
	"github.com/koaleygroup/nethra/internal/notify"
	"github.com/koaleygroup/nethra/internal/presence"
	"github.com/koaleygroup/nethra/internal/storage"
	"github.com/koaleygroup/nethra/internal/uplink"
	"github.com/koaleygroup/nethra/internal/version"
)

// ExitError carries a process status. A nil Err means the command already
// wrote the operator-facing line.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Main runs a command and returns the process status.
func Main(cmd *cobra.Command) int {
	prepare(cmd)
	err := cmd.Execute()
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		if exit.Err != nil {
			fmt.Fprintln(cmd.ErrOrStderr(), exit.Err.Error())
		}
		if exit.Code <= 0 {
			return 1
		}
		return exit.Code
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "error: %s\n", err.Error())
	return 1
}

type commonFlags struct {
	configPath string
	logLevel   string
	logFormat  string
}

func (f *commonFlags) load(ov config.Overrides) (config.Config, string, error) {
	if f.logLevel != "" {
		ov.LogLevel = f.logLevel
	}
	if f.logFormat != "" {
		ov.LogFormat = f.logFormat
	}
	return config.Load(f.configPath, ov)
}

func bindCommon(cmd *cobra.Command, flags *commonFlags) {
	cmd.PersistentFlags().StringVar(&flags.configPath, "config", "", "config file (./config.yaml, ./configs/config.yaml, or /etc/nethra/config.yaml)")
	cmd.PersistentFlags().StringVar(&flags.logLevel, "log-level", "", "log level override (debug, info, warn, error)")
	cmd.PersistentFlags().StringVar(&flags.logFormat, "log-format", "", "log format override (text or json)")
}

func prepare(cmd *cobra.Command) {
	cmd.SilenceErrors = true
	cmd.CompletionOptions.DisableDefaultCmd = true
}

func versionCommand(name string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n", name, version.Version)
			return nil
		},
	}
}

func configCommand(load func(cmd *cobra.Command) (config.Config, string, error)) *cobra.Command {
	parent := &cobra.Command{
		Use:   "config",
		Short: "Work with configuration",
	}
	parent.AddCommand(&cobra.Command{
		Use:   "validate",
		Short: "Load configuration and report errors",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, source, err := load(cmd)
			if err != nil {
				return err
			}
			return writeConfigOK(cmd.OutOrStdout(), cfg, source)
		},
	})
	return parent
}

func writeConfigOK(w io.Writer, cfg config.Config, source string) error {
	if source == "" {
		source = "defaults"
	}
	_, err := fmt.Fprintf(w, "config ok\nsource: %s\nname: %s\nlog: %s %s\ninterfaces: include %s; exclude %s\ninterface refresh: %s\nmax subnet size: %d\napi: %s\nuplink: %s\npid file: %s\ncontrol socket: %s\n",
		source,
		cfg.App.Name,
		cfg.App.LogLevel,
		cfg.App.LogFormat,
		joinNames(cfg.Network.Interfaces.Include),
		joinNames(cfg.Network.Interfaces.Exclude),
		cfg.Network.Discovery.InterfaceRefresh,
		cfg.Network.Discovery.MaxSubnetSize,
		apiState(cfg),
		uplinkState(cfg),
		cfg.Daemon.PidFile,
		cfg.Control.Socket,
	)
	return err
}

func joinNames(names []string) string {
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, ",")
}

func apiState(cfg config.Config) string {
	if !cfg.API.Enabled {
		return "off"
	}
	return cfg.APIAddress()
}

func uplinkState(cfg config.Config) string {
	if !cfg.Uplink.Enabled {
		return "off"
	}
	return cfg.Uplink.URL
}

func logStartup(log *slog.Logger, role string, cfg config.Config, source string) {
	if source == "" {
		source = "defaults"
	}
	log.Info("starting", "version", version.Version, "config", source)
	log.Info("watching interfaces",
		"refresh", cfg.Network.Discovery.InterfaceRefresh.String(),
		"max_subnet_size", cfg.Network.Discovery.MaxSubnetSize,
		"include", joinNames(cfg.Network.Interfaces.Include),
		"exclude", joinNames(cfg.Network.Interfaces.Exclude),
	)
	switch role {
	case "daemon":
		if cfg.API.Enabled {
			log.Info("http listener", "addr", cfg.APIAddress())
		} else {
			log.Info("http listener off")
		}
		log.Info("control socket", "path", cfg.Control.Socket)
	case "agent":
		log.Info("http listener off")
	}
	if cfg.Uplink.Enabled {
		log.Info("uplink", "url", cfg.Uplink.URL)
	} else {
		log.Info("uplink off")
	}
}

func newEngine(log *slog.Logger, cfg config.Config, store *storage.Store) (*agent.Engine, error) {
	source := network.LiveSource{Policy: network.Policy{
		Include:       cfg.Network.Interfaces.Include,
		Exclude:       cfg.Network.Interfaces.Exclude,
		MaxSubnetSize: cfg.Network.Discovery.MaxSubnetSize,
	}}
	catalog := discovery.NewCatalog()
	tracker := presence.NewTracker(cfg.Presence.SuspectedAfter, cfg.Presence.OfflineAfter)
	if store != nil {
		devices, sessions, err := store.Load()
		if err != nil {
			return nil, err
		}
		tracker.Restore(devices, sessions, time.Now())
		log.Info("restored inventory", "devices", len(devices), "sessions", len(sessions))
	}
	bus := events.NewBus()
	counters := &metrics.Counters{}
	workers := []discovery.Worker{
		discovery.SelfWorker{Source: source, Interval: cfg.Network.Discovery.ScanInterval},
	}
	if cfg.Network.Discovery.IPv6 {
		workers = append(workers, discovery.NewNDPWorker(2*time.Second))
	}
	if cfg.Network.Discovery.ARP {
		workers = append(workers,
			discovery.NewNeighborWorker(2*time.Second),
			discovery.ARPWorker{
				Source:   source,
				Interval: cfg.Network.Discovery.ScanInterval,
				Log:      func(err error) { log.Warn("arp sweep", "err", err) },
			},
		)
	}
	if cfg.Network.Discovery.DHCP {
		if cfg.Network.Discovery.DHCPLeaseFile == "" {
			log.Warn("dhcp discovery is enabled without a lease file")
		} else {
			workers = append(workers, discovery.DHCPWorker{
				Path:     cfg.Network.Discovery.DHCPLeaseFile,
				Interval: cfg.Network.Discovery.ScanInterval,
			})
		}
	}
	if cfg.Network.Discovery.ICMP {
		workers = append(workers, discovery.ICMPWorker{
			Catalog:  catalog,
			Interval: cfg.Network.Discovery.ScanInterval,
		})
	}
	var classes *classifier.Classifier
	if cfg.Identification.Enabled {
		oui, err := classifier.NewOUI(cfg.Identification.OUIDatabase)
		if err != nil {
			log.Warn("oui database", "err", err)
			oui, _ = classifier.NewOUI("")
		}
		classes = classifier.New(oui, cfg.Identification.MinimumConfidence)
		if cfg.Network.Discovery.MDNS {
			workers = append(workers, classifier.MDNSWorker{Browser: classifier.ZeroconfBrowser{}})
		}
	}
	persist := func(deviceID string, raw []presence.Event, class storage.Classification) {
		if store == nil || deviceID == "" {
			return
		}
		device, ok := deviceByID(tracker, deviceID)
		if !ok {
			return
		}
		saved, err := store.SaveDevice(device, sessionsFor(tracker, deviceID), raw, class)
		if err != nil {
			counters.DatabaseError()
			log.Error("save device", "device", deviceID, "err", err)
			return
		}
		counters.Event(len(saved))
		for _, event := range saved {
			bus.Publish(event)
		}
	}
	eng := &agent.Engine{
		Log:      log,
		Interval: cfg.Network.Discovery.InterfaceRefresh,
		Source:   source,
		Events:   bus,
		Counters: counters,
		OnSnapshot: func(snap network.Snapshot) {
			if store == nil {
				return
			}
			emitted, err := store.SyncInterfaces(snap)
			if err != nil {
				log.Error("save interfaces", "err", err)
				return
			}
			for _, event := range emitted {
				log.Info(event.Type, "name", event.Metadata["name"])
				bus.Publish(event)
			}
		},
		Discovery: &discovery.Runner{
			Log:     log,
			Bus:     discovery.NewBus(4096),
			Workers: workers,
			Handle: func(obs discovery.Observation) {
				catalog.Note(obs)
				if obs.IP != nil {
					if stored, ok := catalog.Get(obs.IP); ok {
						if len(obs.MAC) == 0 {
							obs.MAC = stored.MAC
						}
						if obs.Hostname == "" {
							obs.Hostname = stored.Hostname
						}
						if len(stored.Services) > 0 {
							obs.Services = stored.Services
						}
					}
				}
				if store != nil && len(obs.MAC) > 0 {
					if target, ok := store.Canonical(obs.MAC.String()); ok {
						if mac, err := net.ParseMAC(target); err == nil {
							obs.MAC = mac
						}
					}
				}
				counters.Observation()
				raw := tracker.Observe(obs)
				for _, event := range raw {
					log.Info(event.Type, "device", event.DeviceID)
				}
				class := storage.Classification{}
				if classes != nil && len(obs.MAC) > 0 {
					result, vendor, changed := classes.Note(obs)
					class = storage.Classification{
						Vendor: vendor, Type: result.Type, Confidence: result.Confidence,
						Manual: result.Manual, Known: true,
					}
					if vendor != "" {
						log.Debug("device.vendor_identified", "device", obs.MAC.String(), "vendor", vendor)
					}
					if changed && result.Type != "unknown" {
						log.Info("device.type_identified", "device", obs.MAC.String(), "type", result.Type, "confidence", result.Confidence)
					}
				}
				if len(obs.MAC) > 0 {
					persist(obs.MAC.String(), raw, class)
				}
			},
		},
		Services: []agent.Service{{
			Name: "presence",
			Run: func(ctx context.Context) error {
				ticker := time.NewTicker(5 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return nil
					case <-ticker.C:
						grouped := map[string][]presence.Event{}
						for _, event := range tracker.Advance(time.Now()) {
							log.Info(event.Type, "device", event.DeviceID)
							grouped[event.DeviceID] = append(grouped[event.DeviceID], event)
						}
						for id, events := range grouped {
							persist(id, events, storage.Classification{})
						}
					}
				}
			},
		}},
	}
	if cfg.Uplink.Enabled {
		agentID := cfg.Uplink.AgentID
		if agentID == "" {
			agentID, _ = os.Hostname()
		}
		client := &uplink.Client{
			URL: cfg.Uplink.URL, Token: cfg.Uplink.Token, AgentID: agentID,
			Name: cfg.App.Name, Version: version.Version, Store: store, Bus: bus,
		}
		eng.Services = append(eng.Services, agent.Service{Name: "uplink", Run: client.Run})
	}
	return eng, nil
}

func deviceByID(tracker *presence.Tracker, id string) (presence.Device, bool) {
	for _, device := range tracker.Devices() {
		if device.ID == id {
			return device, true
		}
	}
	return presence.Device{}, false
}

func sessionsFor(tracker *presence.Tracker, id string) []presence.Session {
	var sessions []presence.Session
	for _, session := range tracker.Sessions() {
		if session.DeviceID == id {
			sessions = append(sessions, session)
		}
	}
	return sessions
}

func notifyContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func optionalBool(flagName, value string) (*bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", flagName, err)
	}
	return &parsed, nil
}

func startNotify(ctx context.Context, log *slog.Logger, cfg config.Config, bus *events.Bus) {
	sender := notify.Sender{
		WebhookURL:    cfg.Notify.WebhookURL,
		TelegramToken: cfg.Notify.TelegramToken,
		TelegramChat:  cfg.Notify.TelegramChat,
		Log:           log,
	}
	if !sender.Enabled() || bus == nil {
		return
	}
	ch, _ := bus.Subscribe(32)
	go sender.Run(ctx, ch)
}

func runScan(ctx context.Context, cfg config.Config, repeat int, interval time.Duration, output string, stdout io.Writer) error {
	if repeat < 1 {
		return errors.New("repeat must be at least 1")
	}
	if interval < 0 {
		return errors.New("interval must be zero or positive")
	}
	switch output {
	case "text", "json":
	default:
		return fmt.Errorf("output %q is not supported", output)
	}
	if interval == 0 {
		interval = cfg.Network.Discovery.InterfaceRefresh
	}
	src := network.LiveSource{Policy: network.Policy{
		Include:       cfg.Network.Interfaces.Include,
		Exclude:       cfg.Network.Interfaces.Exclude,
		MaxSubnetSize: cfg.Network.Discovery.MaxSubnetSize,
	}}
	for i := 0; i < repeat; i++ {
		if err := ctx.Err(); err != nil {
			return nil
		}
		if i > 0 {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
		}
		opts := discovery.CollectOptions{Source: src}
		if cfg.Network.Discovery.DHCP {
			opts.LeaseFile = cfg.Network.Discovery.DHCPLeaseFile
		}
		scan, err := discovery.Collect(ctx, opts)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if output == "json" {
			var err error
			if repeat == 1 {
				err = discovery.WriteJSON(stdout, scan)
			} else {
				err = discovery.WriteJSONLine(stdout, scan)
			}
			if err != nil {
				return err
			}
			continue
		}
		if repeat > 1 {
			if _, err := fmt.Fprintf(stdout, "snapshot %d of %d\n", i+1, repeat); err != nil {
				return err
			}
		}
		if err := discovery.FormatText(stdout, scan); err != nil {
			return err
		}
		if repeat > 1 && i+1 < repeat {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return err
			}
		}
	}
	return nil
}
