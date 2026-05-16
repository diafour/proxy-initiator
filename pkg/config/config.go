package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Listeners []Listener `yaml:"listeners"`
}

type Listener struct {
	Name    string   `yaml:"name"`
	Listen  string   `yaml:"listen"`
	Command string   `yaml:"command"`
	Timeout Duration `yaml:"timeout"`
}

var defaultTimeout = 15 * time.Second

const Example= `
listeners:
  - listen: "127.0.0.1:1080"
    command: "ssh -N user@host1.example.com"
    timeout: 15s

  - listen: "127.0.0.1:1081"
    command: "ssh -D {port} -N -i /path/to/key user@host2.example.com"
    timeout: 30s
`


// Tokens returns the command as a token slice with {port} guaranteed to be
// present. If the command does not contain {port}, "-D {port}" is injected
// right after the binary name (standard SSH -D convention).
func (l *Listener) Tokens() []string {
	tokens := strings.Fields(l.Command)
	for _, tok := range tokens {
		if strings.Contains(tok, "{port}") {
			return tokens
		}
	}
	result := make([]string, 0, len(tokens)+2)
	result = append(result, tokens[0])
	result = append(result, "-D", "{port}")
	result = append(result, tokens[1:]...)
	return result
}

// Duration wraps time.Duration to support YAML unmarshaling from strings like
// "15s", "1m30s".
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	d.Duration = parsed
	return nil
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if len(c.Listeners) == 0 {
		return fmt.Errorf("config has no listeners")
	}
	for i := range c.Listeners {
		l := &c.Listeners[i]
		if l.Listen == "" {
			return fmt.Errorf("listeners[%d]: listen is required", i)
		}
		if l.Command == "" {
			return fmt.Errorf("listeners[%d]: command is required", i)
		}
		if len(strings.Fields(l.Command)) == 0 {
			return fmt.Errorf("listeners[%d]: command is empty", i)
		}
		if l.Timeout.Duration == 0 {
			l.Timeout.Duration = defaultTimeout
		}
		if l.Name == "" {
			l.Name = l.Listen
		}
	}
	return nil
}
