package classifier

import (
	"net"
	"strings"
	"sync"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
)

const unknownType = "unknown"

// Evidence is one signal that contributed to a classification.
type Evidence struct {
	Source string
	Detail string
	Weight float64
}

// Result is a device category and the evidence behind it.
type Result struct {
	Type       string
	Confidence float64
	Evidence   []Evidence
	UpdatedAt  time.Time
	Manual     bool
}

// Classifier scores observations. A manual override replaces later scores.
type Classifier struct {
	OUI     *OUI
	Minimum float64
	mu      sync.Mutex
	results map[string]Result
	manual  map[string]Result
}

// New returns a classifier. minimum below 0.40 is raised to 0.40, which is
// the floor for a type other than unknown.
func New(oui *OUI, minimum float64) *Classifier {
	if minimum < 0.40 {
		minimum = 0.40
	}
	if minimum > 1 {
		minimum = 1
	}
	return &Classifier{
		OUI:     oui,
		Minimum: minimum,
		results: map[string]Result{},
		manual:  map[string]Result{},
	}
}

// Override pins mac to deviceType until the process restarts.
func (c *Classifier) Override(mac net.HardwareAddr, deviceType string) Result {
	result := Result{
		Type:       deviceType,
		Confidence: 1,
		Evidence:   []Evidence{{Source: "manual", Detail: deviceType, Weight: 1}},
		UpdatedAt:  time.Now().UTC(),
		Manual:     true,
	}
	if c == nil || len(mac) == 0 {
		return result
	}
	id := mac.String()
	c.mu.Lock()
	c.manual[id] = result
	c.results[id] = result
	c.mu.Unlock()
	return result
}

// Note scores obs. changed is true when the stored type or confidence moved.
// Vendor text is included when the OUI database knows the MAC. The vendor
// alone never selects a device type.
func (c *Classifier) Note(obs discovery.Observation) (Result, string, bool) {
	if c == nil || len(obs.MAC) == 0 {
		return Result{Type: unknownType}, "", false
	}
	id := obs.MAC.String()
	c.mu.Lock()
	defer c.mu.Unlock()
	if manual, ok := c.manual[id]; ok {
		return manual, "", false
	}
	vendor, _ := c.OUI.Lookup(obs.MAC)
	result := score(obs, vendor, c.Minimum, obs.SeenAt)
	previous := c.results[id]
	changed := previous.Type != result.Type || previous.Confidence != result.Confidence
	c.results[id] = result
	return result, vendor, changed
}

// Get returns the latest result for mac.
func (c *Classifier) Get(mac net.HardwareAddr) (Result, bool) {
	if c == nil || len(mac) == 0 {
		return Result{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	result, ok := c.results[mac.String()]
	return result, ok
}

func score(obs discovery.Observation, vendor string, minimum float64, at time.Time) Result {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	totals := map[string]float64{}
	var evidence []Evidence
	add := func(kind, source, detail string, weight float64) {
		if kind == "" || weight <= 0 {
			return
		}
		totals[kind] += weight
		evidence = append(evidence, Evidence{Source: source, Detail: detail, Weight: weight})
	}
	host := strings.ToLower(obs.Hostname)
	for _, rule := range hostnameRules {
		if strings.Contains(host, rule.needle) {
			add(rule.kind, "hostname", obs.Hostname, rule.weight)
		}
	}
	for _, service := range obs.Services {
		for _, rule := range serviceRules {
			if strings.Contains(strings.ToLower(service), rule.needle) {
				add(rule.kind, "mdns", service, rule.weight)
			}
		}
	}
	vendorKind, vendorWeight := vendorHint(vendor)
	if vendorKind != "" {
		add(vendorKind, "vendor", vendor, vendorWeight)
	}
	bestKind := unknownType
	best := 0.0
	for kind, total := range totals {
		if total > best {
			best = total
			bestKind = kind
		}
	}
	if best > 1 {
		best = 1
	}
	if best < minimum {
		bestKind = unknownType
	}
	if vendor != "" {
		evidence = append(evidence, Evidence{Source: "vendor", Detail: vendor, Weight: 0})
	}
	return Result{Type: bestKind, Confidence: best, Evidence: evidence, UpdatedAt: at.UTC()}
}

func vendorHint(vendor string) (string, float64) {
	name := strings.ToLower(vendor)
	switch {
	case name == "":
		return "", 0
	case strings.Contains(name, "espressif"):
		return "iot", 0.35
	case strings.Contains(name, "raspberry"):
		return "computer", 0.30
	case strings.Contains(name, "nest"):
		return "iot", 0.40
	case strings.Contains(name, "philips lighting"):
		return "iot", 0.45
	default:
		return "", 0
	}
}

type rule struct {
	needle string
	kind   string
	weight float64
}

var hostnameRules = []rule{
	{"iphone", "phone", 0.75},
	{"android", "phone", 0.60},
	{"ipad", "tablet", 0.75},
	{"macbook", "laptop", 0.70},
	{"laptop", "laptop", 0.55},
	{"imac", "desktop", 0.70},
	{"desktop", "desktop", 0.55},
	{"bravia", "television", 0.70},
	{"roku", "television", 0.70},
	{"chromecast", "television", 0.70},
	{"-tv", "television", 0.45},
	{"printer", "printer", 0.70},
	{"router", "router", 0.55},
	{"gateway", "router", 0.40},
	{"nas", "server", 0.45},
	{"esp", "iot", 0.55},
}

var serviceRules = []rule{
	{"_ipp._tcp", "printer", 0.80},
	{"_printer._tcp", "printer", 0.80},
	{"_googlecast._tcp", "television", 0.75},
	{"_hap._tcp", "iot", 0.65},
	{"_airplay._tcp", "television", 0.45},
	{"_smb._tcp", "computer", 0.30},
	{"_spotify-connect._tcp", "iot", 0.40},
}
