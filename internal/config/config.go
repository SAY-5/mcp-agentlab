// Package config loads a YAML config describing which tool servers to spawn
// and a task plan path.
package config

import (
	"fmt"
	"os"
	"time"

	"github.com/SAY-5/mcp-agentlab/internal/orchestrator"
	"gopkg.in/yaml.v3"
)

// ToolSpec describes one tool server to launch.
type ToolSpec struct {
	Name string   `yaml:"name"`
	Cmd  []string `yaml:"cmd"`
	Env  []string `yaml:"env,omitempty"`
}

// Config is the top-level shape.
type Config struct {
	Tools        []ToolSpec           `yaml:"tools"`
	Task         string               `yaml:"task"`
	Orchestrator orchestrator.Config  `yaml:"orchestrator"`
	StepTimeout  time.Duration        `yaml:"step_timeout,omitempty"` // legacy alias
}

// Load reads YAML from path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}
	if len(c.Tools) == 0 {
		return nil, fmt.Errorf("config: no tools declared")
	}
	if c.Task == "" {
		return nil, fmt.Errorf("config: task path is required")
	}
	if c.Orchestrator.MaxSteps == 0 {
		c.Orchestrator = orchestrator.DefaultConfig()
	}
	return &c, nil
}
