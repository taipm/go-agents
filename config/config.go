// Package config provides configuration loading functionality.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	goagents "github.com/taipm/go-agents"
	"gopkg.in/yaml.v3"
)

// CrewConfig represents the crew configuration from YAML.
type CrewConfig struct {
	Version     string                 `yaml:"version"`
	Description string                 `yaml:"description"`
	EntryPoint  string                 `yaml:"entry_point"`
	Agents      []string               `yaml:"agents"`
	Settings    goagents.CrewSettings  `yaml:"settings"`
	Routing     goagents.RoutingConfig `yaml:"routing"`
}

// AgentConfig represents an agent configuration from YAML.
type AgentConfig struct {
	ID             string   `yaml:"id"`
	Name           string   `yaml:"name"`
	Role           string   `yaml:"role"`
	Backstory      string   `yaml:"backstory"`
	Description    string   `yaml:"description"`
	Model          string   `yaml:"model"`
	Temperature    float64  `yaml:"temperature"`
	IsTerminal     bool     `yaml:"is_terminal"`
	Tools          []string `yaml:"tools"`
	HandoffTargets []string `yaml:"handoff_targets"`
	SystemPrompt   string   `yaml:"system_prompt"`
}

// LoadCrewConfig loads a crew configuration from a YAML file.
func LoadCrewConfig(path string) (*CrewConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read crew config: %w", err)
	}

	var config CrewConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse crew config: %w", err)
	}

	// Apply defaults
	if config.Settings.TimeoutSeconds == 0 {
		config.Settings.TimeoutSeconds = goagents.DefaultTimeout
	}

	return &config, nil
}

// LoadAgentConfig loads an agent configuration from a YAML file.
func LoadAgentConfig(path string) (*AgentConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read agent config: %w", err)
	}

	var config AgentConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse agent config: %w", err)
	}

	// Apply defaults
	if config.Model == "" {
		config.Model = goagents.DefaultModel
	}
	if config.Temperature == 0 {
		config.Temperature = goagents.DefaultTemperature
	}

	return &config, nil
}

// LoadAgentConfigs loads all agent configurations from a directory.
func LoadAgentConfigs(dir string) ([]*AgentConfig, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read agents directory: %w", err)
	}

	var configs []*AgentConfig
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}

		config, err := LoadAgentConfig(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("failed to load agent config %s: %w", name, err)
		}

		configs = append(configs, config)
	}

	return configs, nil
}

// ToolRegistry holds available tools for agent creation.
type ToolRegistry struct {
	tools map[string]*goagents.Tool
}

// NewToolRegistry creates a new tool registry.
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]*goagents.Tool),
	}
}

// Register adds a tool to the registry.
func (r *ToolRegistry) Register(tool *goagents.Tool) {
	r.tools[tool.Name] = tool
}

// RegisterAll adds multiple tools to the registry.
func (r *ToolRegistry) RegisterAll(tools []*goagents.Tool) {
	for _, tool := range tools {
		r.Register(tool)
	}
}

// Get returns a tool by name.
func (r *ToolRegistry) Get(name string) *goagents.Tool {
	return r.tools[name]
}

// GetAll returns all registered tools.
func (r *ToolRegistry) GetAll() []*goagents.Tool {
	result := make([]*goagents.Tool, 0, len(r.tools))
	for _, tool := range r.tools {
		result = append(result, tool)
	}
	return result
}

// CreateAgentFromConfig creates an Agent from an AgentConfig.
func CreateAgentFromConfig(config *AgentConfig, registry *ToolRegistry) *goagents.Agent {
	agent := &goagents.Agent{
		ID:             config.ID,
		Name:           config.Name,
		Role:           config.Role,
		Backstory:      config.Backstory,
		Description:    config.Description,
		Model:          config.Model,
		Temperature:    config.Temperature,
		IsTerminal:     config.IsTerminal,
		HandoffTargets: config.HandoffTargets,
		SystemPrompt:   config.SystemPrompt,
	}

	// Add tools from registry
	if registry != nil {
		for _, toolName := range config.Tools {
			if tool := registry.Get(toolName); tool != nil {
				agent.Tools = append(agent.Tools, tool)
			}
		}
	}

	return agent
}

// CreateCrewFromConfig creates a Crew from configurations.
func CreateCrewFromConfig(crewConfig *CrewConfig, agentConfigs []*AgentConfig, registry *ToolRegistry) (*goagents.Crew, error) {
	// Create agents
	agentMap := make(map[string]*goagents.Agent)
	var agents []*goagents.Agent

	for _, ac := range agentConfigs {
		agent := CreateAgentFromConfig(ac, registry)
		agentMap[agent.ID] = agent
		agents = append(agents, agent)
	}

	// Determine max values
	maxRounds := goagents.DefaultMaxRounds
	maxHandoffs := goagents.DefaultMaxHandoffs

	if crewConfig.Routing.AgentBehaviors != nil {
		// These could be read from settings if needed
	}

	crew := &goagents.Crew{
		Agents:      agents,
		EntryPoint:  crewConfig.EntryPoint,
		MaxRounds:   maxRounds,
		MaxHandoffs: maxHandoffs,
		Routing:     &crewConfig.Routing,
		Settings:    crewConfig.Settings,
	}

	return crew, nil
}

// Loader provides a convenient way to load complete configurations.
type Loader struct {
	configDir string
	registry  *ToolRegistry
}

// NewLoader creates a new configuration loader.
func NewLoader(configDir string) *Loader {
	return &Loader{
		configDir: configDir,
		registry:  NewToolRegistry(),
	}
}

// WithTools adds tools to the loader's registry.
func (l *Loader) WithTools(tools []*goagents.Tool) *Loader {
	l.registry.RegisterAll(tools)
	return l
}

// Load loads the complete crew configuration.
func (l *Loader) Load() (*goagents.Crew, error) {
	// Load crew config
	crewPath := filepath.Join(l.configDir, "crew.yaml")
	crewConfig, err := LoadCrewConfig(crewPath)
	if err != nil {
		// Try crew.yml
		crewPath = filepath.Join(l.configDir, "crew.yml")
		crewConfig, err = LoadCrewConfig(crewPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load crew config: %w", err)
		}
	}

	// Load agent configs
	agentsDir := filepath.Join(l.configDir, "agents")
	agentConfigs, err := LoadAgentConfigs(agentsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to load agent configs: %w", err)
	}

	// Create crew
	return CreateCrewFromConfig(crewConfig, agentConfigs, l.registry)
}

// LoadFromPath is a convenience function to load a crew from a config directory.
func LoadFromPath(configDir string, tools []*goagents.Tool) (*goagents.Crew, error) {
	return NewLoader(configDir).WithTools(tools).Load()
}
