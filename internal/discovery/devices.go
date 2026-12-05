package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/koaleygroup/nethra/internal/network"
)

// Device is a MAC grouped from one or more observations.
type Device struct {
	MAC       string   `json:"mac,omitempty"`
	IPs       []string `json:"ips"`
	Interface string   `json:"interface,omitempty"`
	Sources   []string `json:"sources,omitempty"`
	Hostname  string   `json:"hostname,omitempty"`
}

// ScanOutput is one local discovery pass: interfaces plus devices seen.
type ScanOutput struct {
	network.Snapshot
	Devices []Device `json:"devices,omitempty"`
}

// DevicesFrom groups observations. A MAC is the identity. Observations
// without a MAC are grouped by IP so an ICMP echo is still visible.
func DevicesFrom(observations []Observation) []Device {
	type acc struct {
		device Device
		ips    map[string]struct{}
		srcs   map[string]struct{}
	}
	order := []string{}
	byKey := map[string]*acc{}
	for _, obs := range observations {
		key := obs.MAC.String()
		if key == "" {
			if obs.IP == nil {
				continue
			}
			key = "ip:" + obs.IP.String()
		}
		item := byKey[key]
		if item == nil {
			item = &acc{
				device: Device{MAC: obs.MAC.String(), Interface: obs.Interface, Hostname: obs.Hostname},
				ips:    map[string]struct{}{},
				srcs:   map[string]struct{}{},
			}
			byKey[key] = item
			order = append(order, key)
		}
		if obs.IP != nil {
			item.ips[obs.IP.String()] = struct{}{}
		}
		if obs.Source != "" {
			item.srcs[obs.Source] = struct{}{}
		}
		if item.device.Interface == "" {
			item.device.Interface = obs.Interface
		}
		if item.device.Hostname == "" {
			item.device.Hostname = obs.Hostname
		}
	}
	out := make([]Device, 0, len(order))
	for _, key := range order {
		item := byKey[key]
		item.device.IPs = mapKeys(item.ips)
		item.device.Sources = mapKeys(item.srcs)
		sort.Strings(item.device.IPs)
		sort.Strings(item.device.Sources)
		out = append(out, item.device)
	}
	return out
}

func mapKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	return out
}

// CollectOptions drives one local discovery pass.
type CollectOptions struct {
	Source        network.Source
	Neighbors     func() (string, error)
	IPv6Neighbors func() (string, error)
	Sweeper       ARPSweeper
	Now           func() time.Time
	LeaseFile     string
}

// Collect reads interfaces, the neighbor table, and runs one ARP sweep.
// A failed sweep or neighbor read is a warning. The pass still returns.
func Collect(ctx context.Context, opt CollectOptions) (ScanOutput, error) {
	if opt.Source == nil {
		return ScanOutput{}, fmt.Errorf("network source is missing")
	}
	snap, err := opt.Source.Snapshot(ctx)
	if err != nil {
		return ScanOutput{}, err
	}
	now := opt.Now
	if now == nil {
		now = time.Now
	}
	var observations []Observation
	observations = append(observations, FromSnapshot(snap)...)
	read := opt.Neighbors
	if read == nil {
		read = ReadProcNetARP
	}
	text, err := read()
	if err != nil {
		snap.Warnings = append(snap.Warnings, "neighbor table: "+err.Error())
	} else {
		observations = append(observations, ParseARPTable(text, now().UTC())...)
	}
	readIPv6 := opt.IPv6Neighbors
	if readIPv6 == nil {
		readIPv6 = readIPv6Neighbors
	}
	if readIPv6 != nil {
		text, err := readIPv6()
		if err != nil {
			snap.Warnings = append(snap.Warnings, "ipv6 neighbors: "+err.Error())
		} else {
			observations = append(observations, ParseIPv6Neighbors(text, now().UTC())...)
		}
	}
	sweeper := opt.Sweeper
	if sweeper == nil {
		sweeper = NewSweeper()
	}
	for _, target := range TargetsFromSnapshot(snap) {
		if err := ctx.Err(); err != nil {
			return ScanOutput{}, err
		}
		found, err := sweeper.Sweep(ctx, target)
		if err != nil {
			snap.Warnings = append(snap.Warnings, "arp sweep "+target.Subnet+": "+err.Error())
			continue
		}
		observations = append(observations, found...)
	}
	if opt.LeaseFile != "" {
		text, err := readLeaseFile(opt.LeaseFile)
		if err != nil {
			snap.Warnings = append(snap.Warnings, "dhcp lease file: "+err.Error())
		} else {
			observations = append(observations, ParseLeases(text, now().UTC())...)
		}
	}
	return ScanOutput{Snapshot: snap, Devices: DevicesFrom(observations)}, nil
}

// FormatText writes the interface snapshot and the devices seen with it.
func FormatText(w io.Writer, out ScanOutput) error {
	if err := network.FormatText(w, out.Snapshot); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "DEVICES"); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "MAC\tIP\tINTERFACE\tSOURCE"); err != nil {
		return err
	}
	if len(out.Devices) == 0 {
		if _, err := fmt.Fprintln(tw, "-\t-\t-\t-"); err != nil {
			return err
		}
	}
	for _, device := range out.Devices {
		mac := device.MAC
		if mac == "" {
			mac = "-"
		}
		ips := strings.Join(device.IPs, ",")
		if ips == "" {
			ips = "-"
		}
		iface := device.Interface
		if iface == "" {
			iface = "-"
		}
		sources := strings.Join(device.Sources, ",")
		if sources == "" {
			sources = "-"
		}
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", mac, ips, iface, sources); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// WriteJSON writes one indented scan and a trailing newline.
func WriteJSON(w io.Writer, out ScanOutput) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// WriteJSONLine writes one scan as a single JSON line.
func WriteJSONLine(w io.Writer, out ScanOutput) error {
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = w.Write(append(raw, '\n'))
	return err
}
