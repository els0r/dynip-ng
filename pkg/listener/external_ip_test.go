package listener

import (
	"net"
	"testing"

	"github.com/miekg/dns"
)

func TestValidatePublicIPv4(t *testing.T) {
	var tests = []struct {
		ip      string
		wantErr bool
	}{
		{"8.8.8.8", false},
		{"84.12.1.1", false},
		{"10.0.0.1", true},
		{"172.16.5.4", true},
		{"192.168.1.1", true},
		{"127.0.0.1", true},
		{"169.254.1.1", true},
		{"100.64.0.1", true},
		{"0.0.0.0", true},
		{"224.0.0.1", true},
		{"255.255.255.255", true},
		{"192.0.2.10", true},
		{"2001:4860:4860::8888", true},
	}

	for _, test := range tests {
		t.Run(test.ip, func(t *testing.T) {
			err := validatePublicIPv4(net.ParseIP(test.ip))
			if (err != nil) != test.wantErr {
				t.Fatalf("validatePublicIPv4(%s): got err %v, want error: %v", test.ip, err, test.wantErr)
			}
		})
	}
}

func mustRR(t *testing.T, s string) dns.RR {
	t.Helper()
	rr, err := dns.NewRR(s)
	if err != nil {
		t.Fatalf("failed to parse RR %q: %s", s, err)
	}
	return rr
}

func TestExternalIPFromReply(t *testing.T) {
	var tests = []struct {
		name    string
		rcode   int
		answer  []string
		want    string
		wantErr bool
	}{
		{"public A record", dns.RcodeSuccess, []string{"myip.opendns.com. 0 IN A 84.12.1.1"}, "84.12.1.1", false},
		{"CNAME before A record", dns.RcodeSuccess, []string{
			"myip.opendns.com. 0 IN CNAME other.example.",
			"other.example. 0 IN A 84.12.1.1",
		}, "84.12.1.1", false},
		{"only CNAME does not panic", dns.RcodeSuccess, []string{"myip.opendns.com. 0 IN CNAME other.example."}, "", true},
		{"private A record", dns.RcodeSuccess, []string{"myip.opendns.com. 0 IN A 192.168.1.1"}, "", true},
		{"empty answer", dns.RcodeSuccess, nil, "", true},
		{"server failure", dns.RcodeServerFailure, nil, "", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reply := new(dns.Msg)
			reply.Rcode = test.rcode
			for _, a := range test.answer {
				reply.Answer = append(reply.Answer, mustRR(t, a))
			}

			ip, err := externalIPFromReply(reply)
			if (err != nil) != test.wantErr {
				t.Fatalf("got err %v, want error: %v", err, test.wantErr)
			}
			if !test.wantErr && ip.String() != test.want {
				t.Fatalf("got IP %s, want %s", ip, test.want)
			}
		})
	}

	t.Run("nil reply", func(t *testing.T) {
		if _, err := externalIPFromReply(nil); err == nil {
			t.Fatal("expected error for nil reply")
		}
	})
}
