package network

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

// FormatText writes an operator-readable snapshot.
func FormatText(w io.Writer, snap Snapshot) error {
	host := snap.Host
	if host == "" {
		host = "-"
	}
	taken := snap.TakenAt.UTC().Format(time.RFC3339)
	if _, err := fmt.Fprintf(w, "host: %s\ntaken_at: %s\n", host, taken); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "INTERFACE\tMAC\tADDRESS\tSUBNET\tGATEWAY\tSCAN"); err != nil {
		return err
	}
	if len(snap.Interfaces) == 0 {
		if _, err := fmt.Fprintln(tw, "-\t-\t-\t-\t-\t-"); err != nil {
			return err
		}
	}
	for _, iface := range snap.Interfaces {
		if len(iface.Addresses) == 0 {
			if _, err := fmt.Fprintf(tw, "%s\t%s\t-\t-\t-\t-\n", iface.Name, iface.MAC); err != nil {
				return err
			}
			continue
		}
		for i, addr := range iface.Addresses {
			name, mac := "", ""
			if i == 0 {
				name, mac = iface.Name, iface.MAC
			}
			gw := addr.Gateway
			if gw == "" {
				gw = "-"
			}
			address := "-"
			if addr.IP != "" && addr.Prefix > 0 {
				address = fmt.Sprintf("%s/%d", addr.IP, addr.Prefix)
			} else if addr.IP != "" {
				address = addr.IP
			}
			subnet := addr.Subnet
			if subnet == "" {
				subnet = "-"
			}
			if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", name, mac, address, subnet, gw, scanCell(addr)); err != nil {
				return err
			}
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(snap.Ignored) > 0 {
		parts := make([]string, len(snap.Ignored))
		for i, item := range snap.Ignored {
			parts[i] = fmt.Sprintf("%s (%s)", item.Name, item.Reason)
		}
		if _, err := fmt.Fprintf(w, "ignored: %s\n", strings.Join(parts, ", ")); err != nil {
			return err
		}
	}
	for _, warning := range snap.Warnings {
		if _, err := fmt.Fprintf(w, "warning: %s\n", warning); err != nil {
			return err
		}
	}
	return nil
}

func scanCell(addr Address) string {
	if addr.Scannable {
		return "yes"
	}
	if addr.SkipReason != "" {
		return "no (" + addr.SkipReason + ")"
	}
	return "no"
}

// FormatJSON writes one indented snapshot and a trailing newline.
func FormatJSON(w io.Writer, snap Snapshot) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(snap)
}

// FormatJSONLine writes one snapshot as a single JSON line.
func FormatJSONLine(w io.Writer, snap Snapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = w.Write(append(raw, '\n'))
	return err
}
