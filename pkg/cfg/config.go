// Package cfg configures the dyn-ip daemon
package cfg

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/els0r/telemetry/logging"
	yaml "gopkg.in/yaml.v3"
)

// Config holds the dyn-ip configuration
type Config struct {
	// Listen configures where to listen for IP updates
	Listen *ListenConfig

	// StateFile stores the location of the state file
	State *StateConfig

	// Destinations stores all places to be updated
	Destinations *DestinationsConfig

	// Logging configuration
	Logging *LoggingConfig `yaml:"logging"`
}

// StateConfig configures how the state should be kept and where
type StateConfig struct {
	// Type of state tracking (file, memory, etc.)
	Type string

	// Location of the state resource
	Location string
}

func (s *StateConfig) validate() error {
	t := strings.ToLower(s.Type)

	switch t {
	case "memory", "file":
		break
	default:
		return fmt.Errorf("state type %q is not (yet) supported", s.Type)
	}
	if s.Location == "" && t != "memory" {
		return fmt.Errorf("state location not provided")
	}
	return nil
}

// LoggingConfig can reconfigure the program logger
type LoggingConfig struct {
	// Level is the minimum log level: debug, info, warn or error
	Level string `yaml:"level"`

	// Encoding is the log line format: logfmt, json or plain
	Encoding string `yaml:"encoding"`

	// Output is where logs are written: stdout, stderr, devnull or a file path
	Output string `yaml:"output"`
}

func (l *LoggingConfig) validate() error {
	if logging.LevelFromString(l.Level) == logging.LevelUnknown {
		return fmt.Errorf("logging: unknown level %q", l.Level)
	}
	switch logging.Encoding(l.Encoding) {
	case logging.EncodingLogfmt, logging.EncodingJSON, logging.EncodingPlain:
	default:
		return fmt.Errorf("logging: unknown encoding %q", l.Encoding)
	}
	if l.Output == "" {
		return fmt.Errorf("logging: no output provided")
	}
	return nil
}

// DestinationsConfig stores all output destinations
type DestinationsConfig struct {
	// configures the cloudflare API
	Cloudflare *CloudflareAPI `yaml:"cloudflare,omitempty"`
	// configures the file update config
	File *FileConfig `yaml:"file,omitempty"`
}

// FileConfig stores parameters for
type FileConfig struct {
	Template string `yaml:"template"`
	Output   string `yaml:"output"`
}

func (f *FileConfig) validate() error {
	if f.Template == "" {
		return fmt.Errorf("file: no input template provided")
	}
	if f.Output == "" {
		return fmt.Errorf("file: no output file provided")
	}
	return nil
}

func (d DestinationsConfig) validate() error {
	var sections []validator

	// check if there is at least one destination configured
	if d.Cloudflare != nil {
		sections = append(sections, d.Cloudflare)
	}
	if d.File != nil {
		sections = append(sections, d.File)
	}
	if len(sections) == 0 {
		return fmt.Errorf("no destination for IP provided. Need at least one")
	}

	// run all config subsection validators. Order matters here
	for _, section := range sections {
		err := section.validate()
		if err != nil {
			return err
		}
	}
	return nil
}

// ListenConfig configures the listener
type ListenConfig struct {
	// External interface to monitor changes on
	Iface string

	// IsLAN is true if the interface is assigned a private IP address
	IsLAN bool `yaml:"isLan"`

	// Interval stores the time between periodic checks
	Interval int
}

// CloudflareAPI configures the accessto cloudflare
type CloudflareAPI struct {
	Access struct {
		// Token is the API token for Cloudflare
		Token string

		// Key is the API key for Cloudflare
		Key string

		// Email is the email associated with the API key
		Email string
	}

	// list of Zones to update
	Zones map[string]*Zone
}

// Zone stores the DNS objects that should be updated
type Zone struct {
	// Record to change
	Record string
}

func (z *Zone) validate() error {
	return nil
}

func (c *CloudflareAPI) validate() error {
	if c.Access.Token == "" {
		if c.Access.Key == "" {
			return fmt.Errorf("cloudflare: no API key or token provided")
		}
		if c.Access.Email == "" {
			return fmt.Errorf("cloudflare: no API email provided")
		}
	}
	if len(c.Zones) == 0 {
		return fmt.Errorf("cloudflare: no zone to update record in provided")
	}
	for name, zone := range c.Zones {
		if name == "" {
			return fmt.Errorf("cloudflare: zone with no name provided")
		}
		err := zone.validate()
		if err != nil {
			return err
		}
	}
	return nil
}

// New creates a default configuration
func New() *Config {
	return &Config{
		State: &StateConfig{
			Type: "memory", // by default, track the state in memory
		},
		Listen: &ListenConfig{
			Interval: 5, // standard check is every 5 minutes
		},
		Logging: &LoggingConfig{
			Level:    "info",
			Encoding: string(logging.EncodingLogfmt),
			Output:   "stdout",
		},
	}
}

// String provides quick info about what this configuration updates
func (c *Config) String() string {
	return c.Listen.String()
}

// String provides quick info about what the listener does
func (l *ListenConfig) String() string {
	return fmt.Sprintf("updates every: %dm; Iface: %q",
		l.Interval,
		l.Iface,
	)
}

// the validator interface is a contract to show if a concrete type is
// configured according to its predefined value range
type validator interface {
	validate() error
}

func (l *ListenConfig) validate() error {
	if l.Iface == "" {
		return fmt.Errorf("listener: no interface provided on which daemon monitors changes")
	}
	if l.Interval <= 0 {
		return fmt.Errorf("listener: checking period must be greater zero (minutes)")
	}
	return nil
}

func (c *Config) validate() error {
	if c.Listen == nil {
		return fmt.Errorf("no listener configuration provided")
	}
	if c.Destinations == nil {
		return fmt.Errorf("no destination configuration provided")
	}
	if c.State == nil {
		return fmt.Errorf("no state configuration provided")
	}
	if c.Logging == nil {
		return fmt.Errorf("no logging configuration provided")
	}
	return nil
}

// Validate validates the configuration file
func (c *Config) Validate() error {
	// run all config subsection validators. Order matters here
	for _, section := range []validator{
		c,
		c.Listen,
		c.State,
		c.Destinations,
		c.Logging,
	} {
		err := section.validate()
		if err != nil {
			return err
		}
	}
	return nil
}

// Parse parses the configuration from an io.Reader
func Parse(src io.Reader) (*Config, error) {
	c := New()

	err := yaml.NewDecoder(src).Decode(c)
	if err != nil {
		return nil, err
	}

	err = c.Validate()
	if err != nil {
		return nil, err
	}
	return c, nil
}

// ParseFile parses the configuration from a file
func ParseFile(path string) (*Config, error) {
	fd, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fd.Close()
	return Parse(fd)
}

// CheckPermissions returns an error if the configuration file at path can be read by
// anyone other than its owner. The file can hold Cloudflare credentials, so it should
// be mode 0600 (or stricter)
func CheckPermissions(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("config file %s is accessible by group/others (mode %04o) and may contain credentials: consider `chmod 600 %s`", path, perm, path)
	}
	return nil
}
