// Package listener monitors IP changes on a network interface
package listener

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"time"

	"github.com/els0r/dynip-ng/pkg/cfg"
	"github.com/els0r/dynip-ng/pkg/listener/state"
	"github.com/els0r/dynip-ng/pkg/update"
	"github.com/els0r/telemetry/logging"
	"github.com/miekg/dns"
)

const defaultUpdateTimeout = 30 * time.Second

func (l *Listener) update(ctx context.Context) {
	var (
		err error
		ip  net.IP
	)

	ctx, cancel := context.WithTimeout(ctx, defaultUpdateTimeout)
	defer cancel()

	logger := logging.FromContext(ctx)

	// reset state if the update failed, so that the next check re-runs all destination updates.
	// The closure reads err when the function returns, not when the defer is registered
	defer func() {
		if err == nil {
			return
		}
		if serr := l.state.Reset(); serr != nil {
			logger.Warn("failed to reset state", "error", serr)
		}
	}()

	// get current ip addresses
	if !l.cfg.IsLAN {
		ip, err = getLocalAddress(l.cfg.Iface)
		if err != nil {
			logger.Error("failed to get interface IP address", "error", err)
			return
		}
	} else {
		logger.Info("getting external IP address")
		// get the IP address via a call to dyn
		ip, err = getExternalIPAddress(ctx)
		if err != nil {
			logger.Error("failed to get external IP address", "error", err)
			return
		}
	}
	logger.Debug("read current IP", "ip", ip.String())

	// assign read out IPs to state
	var ips = state.NewMonitoredIPs(ip)

	// get stored state. A failed read is treated as "nothing stored", which triggers an update
	storedIPs, gerr := l.state.Get()
	if gerr != nil {
		logger.Warn("failed to get state", "error", gerr)
	}

	// check update trigger condition
	if state.Equal(storedIPs, ips) {
		logger.Debug("IP unchanged, nothing to do")
		return
	}
	logger.Info("IP changed, running destination updates", "ipv4", ips.IPv4)

	tstart := time.Now()
	var numErrors int
	for _, u := range l.updaters {
		ulogger := logger.With("destination", u.Name())
		ulogger.Debug("running update")

		// update the IPs at the destination
		if uerr := u.Update(ctx, ips.IPv4); uerr != nil {
			ulogger.Error("destination update failed", "error", uerr)
			numErrors++
		}
	}
	durationMs := time.Since(tstart).Milliseconds()

	switch {
	case numErrors == 0:
		logger.Info("all destinations updated", "duration_ms", durationMs)

		// write state only if all updates were successful
		err = l.state.Set(ips)
		if err != nil {
			logger.Warn("failed to set new state", "error", err)
		}
	case numErrors == len(l.updaters):
		err = fmt.Errorf("all %d destination updates failed", numErrors)
		logger.Error("all destinations failed to update", "duration_ms", durationMs)
	default:
		err = fmt.Errorf("%d of %d destination updates failed", numErrors, len(l.updaters))
		logger.Warn("some destinations failed to update", "failed", numErrors, "total", len(l.updaters), "duration_ms", durationMs)
	}
}

// Listener listens for IP changes on an interface and updates all its configured destinations
type Listener struct {
	state state.State
	cfg   *cfg.ListenConfig

	// units that will receive an update
	updaters []update.Updater
}

// New creates a new listener
func New(cfg *cfg.ListenConfig, state state.State, upds ...update.Updater) (*Listener, error) {
	l := new(Listener)

	if cfg == nil {
		return nil, fmt.Errorf("cannot run without listener config")
	}
	l.cfg = cfg

	// create initial state
	l.state = state

	// opportunistically attempt to load the state
	_, err := l.state.Get()
	if err != nil {
		logging.Logger().Debug("loading state failed", "error", err)
		l.state.Reset()
	}

	// assign updaters
	l.updaters = upds

	return l, nil
}

// Run checks for IP changes right away and then periodically, until ctx is done
func (l *Listener) Run(ctx context.Context) {
	ctx = logging.WithFields(ctx, slog.String("iface", l.cfg.Iface), slog.Bool("is_lan", l.cfg.IsLAN))
	logger := logging.FromContext(ctx)

	logger.Debug("starting listener", "interval_min", l.cfg.Interval)

	// setup time interval for periodic checks
	ticker := time.NewTicker(time.Duration(l.cfg.Interval) * time.Minute)
	defer ticker.Stop()

	// check and update if necessary
	logger.Debug("running initial IP update check")
	l.update(ctx)

	// go into monitoring mode
	for {
		select {
		case <-ticker.C:
			// check and update if necessary
			logger.Debug("running periodic IP update check")
			l.update(ctx)
		case <-ctx.Done():
			logger.Info("stopped listening for IP updates")
			return
		}
	}
}

func getLocalAddress(iface string) (net.IP, error) {

	// get the interface
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return nil, err
	}

	// get all addresses for the interface
	var addrs []net.Addr
	addrs, err = ifi.Addrs()
	if err != nil {
		return nil, err
	}

	return firstIPv4(iface, addrs)
}

// firstIPv4 returns the first IPv4 address in addrs. Only IPv4 is propagated to the
// destinations, and interfaces commonly list an IPv6 (link-local) address first
func firstIPv4(iface string, addrs []net.Addr) (net.IP, error) {
	for _, a := range addrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPAddr:
			ip = v.IP
		case *net.IPNet:
			ip = v.IP
		}
		if ip4 := ip.To4(); ip4 != nil {
			return ip4, nil
		}
	}
	return nil, fmt.Errorf("no IPv4 address found for interface %q", iface)
}

const (
	openDNSResolver = "resolver1.opendns.com."
	extIPHostname   = "myip.opendns.com."
)

// getExternalIPAddress looks up the public IP address behind which the dynip service runs
func getExternalIPAddress(ctx context.Context) (net.IP, error) {
	// get IP of open DNS resolver
	resolverIPs, err := net.LookupIP(openDNSResolver)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve IP of OpenDNS resolver: %w", err)
	}

	// prefer an IPv4 resolver address since we're querying for an A record
	var resolverIP net.IP
	for _, ip := range resolverIPs {
		if ip.To4() != nil {
			resolverIP = ip
			break
		}
	}
	if resolverIP == nil {
		return nil, fmt.Errorf("no IPv4 address found for OpenDNS resolver")
	}

	msg := new(dns.Msg)
	msg.SetQuestion(extIPHostname, dns.TypeA)
	c := new(dns.Client)

	reply, _, err := c.ExchangeContext(ctx, msg, net.JoinHostPort(resolverIP.String(), "53"))
	if err != nil {
		return nil, err
	}
	return externalIPFromReply(reply)
}

// externalIPFromReply extracts the first A record from a DNS reply and checks that it
// is a public IPv4 address. The reply arrives over plain, unauthenticated DNS, so it is
// not trusted to carry anything that should end up in DNS records or config files
func externalIPFromReply(reply *dns.Msg) (net.IP, error) {
	if reply == nil {
		return nil, fmt.Errorf("no DNS reply received")
	}
	if reply.Rcode != dns.RcodeSuccess {
		return nil, fmt.Errorf("DNS query failed: %s", dns.RcodeToString[reply.Rcode])
	}
	for _, rr := range reply.Answer {
		a, ok := rr.(*dns.A)
		if !ok {
			continue
		}
		if err := validatePublicIPv4(a.A); err != nil {
			return nil, err
		}
		return a.A, nil
	}
	return nil, fmt.Errorf("no A record in DNS reply")
}

// nonPublicIPv4 lists special-purpose IPv4 ranges (RFC 6890 et al.) that are not
// caught by the net/netip classification helpers
var nonPublicIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "this" network
	netip.MustParsePrefix("100.64.0.0/10"),   // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved, incl. broadcast
}

// validatePublicIPv4 returns an error if ip is not a publicly routable IPv4 unicast address
func validatePublicIPv4(ip net.IP) error {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return fmt.Errorf("invalid IP address %q", ip)
	}
	addr = addr.Unmap()
	if !addr.Is4() {
		return fmt.Errorf("%s is not an IPv4 address", addr)
	}
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return fmt.Errorf("%s is not a public IPv4 address", addr)
	}
	for _, p := range nonPublicIPv4 {
		if p.Contains(addr) {
			return fmt.Errorf("%s is in special-purpose range %s", addr, p)
		}
	}
	return nil
}
