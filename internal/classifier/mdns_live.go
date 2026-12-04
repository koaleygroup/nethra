package classifier

import (
	"context"
	"strings"

	"github.com/grandcat/zeroconf"
)

// ZeroconfBrowser browses the well-known service types on the local network.
type ZeroconfBrowser struct{}

// Browse sends advertisements until ctx is cancelled or a resolver fails.
func (ZeroconfBrowser) Browse(ctx context.Context, found func(ServiceAd)) error {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return err
	}
	errCh := make(chan error, len(ServiceTypes))
	for _, service := range ServiceTypes {
		entries := make(chan *zeroconf.ServiceEntry)
		go func() {
			for entry := range entries {
				found(adFromEntry(entry))
			}
		}()
		go func(service string, entries chan *zeroconf.ServiceEntry) {
			errCh <- resolver.Browse(ctx, service, "local.", entries)
		}(service, entries)
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		return err
	}
}

func adFromEntry(entry *zeroconf.ServiceEntry) ServiceAd {
	if entry == nil {
		return ServiceAd{}
	}
	return ServiceAd{
		Name: entry.Instance,
		Type: strings.TrimSuffix(entry.Service, ".local."),
		Host: entry.HostName,
		IPs:  append(entry.AddrIPv4, entry.AddrIPv6...),
	}
}
