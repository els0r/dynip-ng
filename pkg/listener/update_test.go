package listener

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/els0r/dynip-ng/pkg/cfg"
	"github.com/els0r/dynip-ng/pkg/listener/state"
)

func TestFirstIPv4(t *testing.T) {
	mustNet := func(s string) *net.IPNet {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return n
	}

	var tests = []struct {
		name    string
		addrs   []net.Addr
		want    string
		wantErr bool
	}{
		{"IPv6 link-local first", []net.Addr{mustNet("fe80::1/64"), mustNet("192.168.1.10/24")}, "192.168.1.10", false},
		{"IPAddr", []net.Addr{&net.IPAddr{IP: net.ParseIP("2001:db8::1")}, &net.IPAddr{IP: net.ParseIP("10.0.0.1")}}, "10.0.0.1", false},
		{"IPv6 only", []net.Addr{mustNet("fe80::1/64"), mustNet("2001:db8::1/64")}, "", true},
		{"no addresses", nil, "", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ip, err := firstIPv4("eth0", test.addrs)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if len(ip) != net.IPv4len {
				t.Errorf("got %d-byte IP, want 4-byte form", len(ip))
			}
			if ip.String() != test.want {
				t.Errorf("got %s, want %s", ip, test.want)
			}
		})
	}
}

type funcUpdater func(ctx context.Context, ip string) error

func (f funcUpdater) Update(ctx context.Context, ip string) error { return f(ctx, ip) }
func (f funcUpdater) Name() string                                { return "func updater" }

// loopbackIface returns the name of an up loopback interface with an IPv4 address
func loopbackIface(t *testing.T) string {
	t.Helper()
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagLoopback == 0 || ifi.Flags&net.FlagUp == 0 {
			continue
		}
		if _, err := getLocalAddress(ifi.Name); err == nil {
			return ifi.Name
		}
	}
	t.Skip("no loopback interface with an IPv4 address")
	return ""
}

func TestUpdateStateHandling(t *testing.T) {
	stale := state.MonitoredIPs{IPv4: "203.0.113.1"}
	failing := funcUpdater(func(context.Context, string) error { return errors.New("boom") })
	ok := funcUpdater(func(context.Context, string) error { return nil })

	var tests = []struct {
		name  string
		iface string
		upds  []funcUpdater
		want  state.MonitoredIPs
	}{
		{"interface lookup fails resets state", "does-not-exist0", []funcUpdater{ok}, state.MonitoredIPs{}},
		{"all updaters fail resets state", "", []funcUpdater{failing}, state.MonitoredIPs{}},
		{"some updaters fail resets state", "", []funcUpdater{ok, failing}, state.MonitoredIPs{}},
		{"success stores new IP", "", []funcUpdater{ok}, state.MonitoredIPs{IPv4: "127.0.0.1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			iface := test.iface
			if iface == "" {
				iface = loopbackIface(t)
			}
			st := state.NewInMemory()
			if err := st.Set(stale); err != nil {
				t.Fatal(err)
			}
			l, err := New(&cfg.ListenConfig{Iface: iface, Interval: 1}, st)
			if err != nil {
				t.Fatal(err)
			}
			for _, u := range test.upds {
				l.updaters = append(l.updaters, u)
			}

			l.update(context.Background())

			got, _ := st.Get()
			if !state.Equal(got, test.want) {
				t.Errorf("state = %s, want %s", got, test.want)
			}
		})
	}
}
