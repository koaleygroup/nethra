package classifier

import (
	"context"
	"net"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
)

// ServiceAd is one mDNS advertisement.
type ServiceAd struct {
	Name string
	Type string
	Host string
	IPs  []net.IP
}

// Browser streams advertisements until ctx is cancelled.
type Browser interface {
	Browse(ctx context.Context, found func(ServiceAd)) error
}

// MDNSWorker turns service advertisements into observations.
type MDNSWorker struct {
	Browser  Browser
	Interval time.Duration
}

// Name identifies the worker in logs.
func (w MDNSWorker) Name() string { return "mdns" }

// Run browses until ctx is cancelled. A browser error returns so the runner
// can log it. The next process start tries again.
func (w MDNSWorker) Run(ctx context.Context, pub discovery.Publisher) error {
	if w.Browser == nil || pub == nil {
		return nil
	}
	return w.Browser.Browse(ctx, func(ad ServiceAd) {
		if len(ad.IPs) == 0 {
			pub.Publish(discovery.Observation{
				Source:   discovery.SourceMDNS,
				Hostname: hostOf(ad),
				Services: []string{ad.Type},
				SeenAt:   time.Now().UTC(),
			})
			return
		}
		for _, ip := range ad.IPs {
			pub.Publish(discovery.Observation{
				IP:       ip,
				Source:   discovery.SourceMDNS,
				Hostname: hostOf(ad),
				Services: []string{ad.Type},
				SeenAt:   time.Now().UTC(),
			})
		}
	})
}

func hostOf(ad ServiceAd) string {
	if ad.Host != "" {
		return ad.Host
	}
	return ad.Name
}

// ServiceTypes are the advertisements the live browser requests.
var ServiceTypes = []string{
	"_http._tcp",
	"_printer._tcp",
	"_ipp._tcp",
	"_airplay._tcp",
	"_googlecast._tcp",
	"_hap._tcp",
	"_smb._tcp",
	"_ssh._tcp",
	"_spotify-connect._tcp",
	"_raop._tcp",
	"_device-info._tcp",
}
