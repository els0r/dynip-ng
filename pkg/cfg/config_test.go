package cfg

import (
	"strings"
	"testing"
)

var validStateConfig = `
state:
        type: file
        location: "/root/.ip-state"
`

var invalidStateConfigs = []string{`
state:
        type: unknown
        location: unknown
`,
	`
state:
        type: file
`}

var validListenConfig = `
listen:
    interval: 10
    iface: eth0
`

var tests = []struct {
	name       string
	shouldPass bool
	cfg        string
}{
	{
		"valid configuration (both destinations)",
		true,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

        zones:
            example.ch:
                record: dynip
    file:
        template: /path/to/template
        output: /path/to/output
        ` + validListenConfig,
	},
	{
		"unsupported state type",
		false,
		`---` + invalidStateConfigs[0] + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

        zones:
            example.ch:
                record: dynip
    file:
        template: /path/to/template
        output: /path/to/output
        ` + validListenConfig,
	},
	{
		"empty state location",
		false,
		`---` + invalidStateConfigs[1] + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

        zones:
            example.ch:
                record: dynip
    file:
        template: /path/to/template
        output: /path/to/output
        ` + validListenConfig,
	},
	{
		"no listen interface",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

        zones:
            example.ch:
                record: dynip
    file:
        template: /path/to/template
        output: /path/to/output

listen:
    interval: 10
        `,
	},
	{
		"valid configuration (cloudflare)",
		true,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

        zones:
            example.ch:
                record: dynip

listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"valid configuration (cloudflare with token)",
		true,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            token: secret_token

        zones:
            example.ch:
                record: dynip

listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"no access section (cloudflare)",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        zones:
            example.ch:
                record: dynip

listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"no email in access (cloudflare)",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
				access:
						key: 123
        zones:
            example.ch:
                record: dynip

listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"empty zone (cloudflare)",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
				access:
						key: 123
        zones:
            example.ch:
                record: ""

listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"no destinations",
		false,
		`---` + validStateConfig + `
listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"valid configuration (file)",
		true,
		`---` + validStateConfig + `
destinations:
    file:
        template: /path/to/template
        output: /path/to/output
listen:
    interval: 10
    iface: eth0
        `,
	},
	{
		"wrong interval value",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com
        zone: example.ch
        record: dynip
listen:
    interval: -1
    iface: eth0
        `,
	},
	{
		"zone missing",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            key: 123
            email: test@example.com

listen:
    interval: -1
    iface: eth0
        `,
	},
	{
		"faulty YAML",
		false,
		`zone: example.ch
-
        `,
	},
	{
		"invalid API configuration - key missing",
		false,
		`---` + validStateConfig + `
destinations:
    cloudflare:
        access:
            email: test@example.com
        record: dynip
listen:
    interval: -1
    iface: eth0
        `,
	},
}

func TestValidate(t *testing.T) {

	// run tests
	for i, test := range tests {
		// run each case as a sub test
		t.Run(test.name, func(t *testing.T) {
			// create reader to parse config
			r := strings.NewReader(test.cfg)

			// parse config
			cfg, err := Parse(r)
			if test.shouldPass {
				if err != nil {
					t.Logf("config: %s", cfg)
					t.Fatalf("[%d] couldn't parse config: %s", i, err)
				}
				t.Log(cfg)
			} else {
				if err == nil {
					t.Log(cfg)
					t.Fatalf("[%d] config parsing should have failed but didn't", i)
				}
				t.Logf("[%d] provoked expected error: %s", i, err)
				return
			}
		})
	}
}

func TestLoggingConfig(t *testing.T) {
	base := `---` + validStateConfig + validListenConfig + `
destinations:
    file:
        template: /path/to/template
        output: /path/to/output
`
	var tests = []struct {
		name     string
		logging  string
		wantErr  string
		expected LoggingConfig
	}{
		{
			name:     "defaults when section is missing",
			expected: LoggingConfig{Level: "info", Encoding: "logfmt", Output: "stdout"},
		},
		{
			name:     "partial section keeps remaining defaults",
			logging:  "logging:\n    level: debug\n",
			expected: LoggingConfig{Level: "debug", Encoding: "logfmt", Output: "stdout"},
		},
		{
			name:     "all fields set",
			logging:  "logging:\n    level: WARN\n    encoding: json\n    output: /var/log/dynip.log\n",
			expected: LoggingConfig{Level: "WARN", Encoding: "json", Output: "/var/log/dynip.log"},
		},
		{
			name:    "unknown level",
			logging: "logging:\n    level: verbose\n",
			wantErr: `unknown level "verbose"`,
		},
		{
			name:    "unknown encoding",
			logging: "logging:\n    encoding: console\n",
			wantErr: `unknown encoding "console"`,
		},
		{
			name:    "empty output",
			logging: "logging:\n    output: \"\"\n",
			wantErr: "no output provided",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := Parse(strings.NewReader(base + test.logging))
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("expected error containing %q, got %v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if *cfg.Logging != test.expected {
				t.Fatalf("expected %+v, got %+v", test.expected, *cfg.Logging)
			}
		})
	}
}
