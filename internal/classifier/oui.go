package classifier

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
)

// OUI maps a MAC prefix to a manufacturer. A file replaces the built-in
// entries for the same prefix and can be swapped without a new binary.
type OUI struct {
	mu      sync.RWMutex
	vendors map[string]string
}

// NewOUI returns the built-in manufacturers, then overlays path when it is set.
func NewOUI(path string) (*OUI, error) {
	db := &OUI{vendors: map[string]string{}}
	for prefix, name := range builtinOUI {
		db.vendors[prefix] = name
	}
	if strings.TrimSpace(path) == "" {
		return db, nil
	}
	if err := db.Load(path); err != nil {
		return nil, err
	}
	return db, nil
}

// Load merges an IEEE-style OUI file into the database.
// Lines may be "AA-BB-CC<tab>(hex)<tab>Vendor" or "AA:BB:CC Vendor".
func (o *OUI) Load(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open oui database: %w", err)
	}
	defer file.Close()
	parsed := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		prefix, vendor, ok := parseOUILine(scanner.Text())
		if !ok {
			continue
		}
		parsed[prefix] = vendor
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read oui database: %w", err)
	}
	o.mu.Lock()
	for prefix, vendor := range parsed {
		o.vendors[prefix] = vendor
	}
	o.mu.Unlock()
	return nil
}

// Lookup returns the manufacturer for mac.
func (o *OUI) Lookup(mac net.HardwareAddr) (string, bool) {
	if o == nil || len(mac) < 3 {
		return "", false
	}
	prefix := fmt.Sprintf("%02x:%02x:%02x", mac[0], mac[1], mac[2])
	o.mu.RLock()
	vendor, ok := o.vendors[prefix]
	o.mu.RUnlock()
	return vendor, ok
}

func parseOUILine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	raw := strings.Trim(fields[0], ",")
	raw = strings.NewReplacer("-", "", ":", "", ".", "").Replace(raw)
	if len(raw) < 6 {
		return "", "", false
	}
	raw = raw[:6]
	for _, r := range raw {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return "", "", false
		}
	}
	prefix := strings.ToLower(raw[0:2] + ":" + raw[2:4] + ":" + raw[4:6])
	vendor := ""
	if strings.Contains(strings.ToLower(fields[1]), "hex") && len(fields) >= 3 {
		vendor = strings.Join(fields[2:], " ")
	} else if strings.Contains(line, ",") {
		parts := strings.SplitN(line, ",", 2)
		vendor = strings.Trim(parts[1], ` "'`)
	} else {
		vendor = strings.Join(fields[1:], " ")
	}
	vendor = strings.TrimSpace(vendor)
	if vendor == "" {
		return "", "", false
	}
	return prefix, vendor, true
}

// A small built-in set so classification works before an OUI file is installed.
var builtinOUI = map[string]string{
	"00:17:88": "Philips Lighting",
	"18:b4:30": "Nest Labs",
	"b8:27:eb": "Raspberry Pi",
	"dc:a6:32": "Raspberry Pi",
	"3c:22:fb": "Apple",
	"f4:f5:d8": "Google",
	"18:fe:34": "Espressif",
	"24:0a:c4": "Espressif",
	"00:1a:11": "Google",
	"ac:bc:32": "Apple",
	"00:04:20": "Slim Devices",
	"00:11:32": "Synology",
	"b0:be:76": "TP-Link",
	"50:c7:bf": "TP-Link",
	"00:1b:63": "Apple",
	"f0:18:98": "Apple",
}
