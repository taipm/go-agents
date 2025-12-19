// Package goagents provides a multi-agent orchestration framework for Go.
//
// go-agents enables building autonomous AI teams that collaborate through
// intelligent routing and task execution. It is inspired by CrewAI and provides:
//
//   - Multi-Agent Orchestration: Build teams of AI agents that work together
//   - Configuration-Driven: Define agents, routing rules, and behaviors in YAML
//   - Signal-Based Routing: Explicit routing signals prevent unpredictable behavior
//   - Tool Integration: Easy-to-define tools with handlers
//   - Streaming Support: Real-time event streaming via SSE
//   - HTTP Server: Built-in HTTP server for API access
//
// Basic usage:
//
//	// Load configuration
//	crew, err := config.LoadFromPath("./config", myTools)
//
//	// Create provider
//	provider := provider.NewOpenAI(apiKey)
//
//	// Create executor
//	executor, err := crew.NewExecutor(crew, provider)
//
//	// Execute
//	result, err := executor.Execute(ctx, "Hello")
//
// See the README.md for detailed documentation and examples.
package goagents

// Version is the current version of go-agents.
const Version = "0.1.0"

// Re-export commonly used types for convenience.
// Users can also import specific packages directly.

// NewTool creates a new Tool with the given parameters.
func NewTool(name, description string, params map[string]interface{}, handler func(ctx interface{}, args map[string]interface{}) (string, error)) *Tool {
	return &Tool{
		Name:        name,
		Description: description,
		Parameters:  params,
	}
}

// NewAgent creates a new Agent with the given ID and name.
func NewAgent(id, name string) *Agent {
	return &Agent{
		ID:          id,
		Name:        name,
		Model:       DefaultModel,
		Temperature: DefaultTemperature,
	}
}

// NewCrew creates a new Crew with default settings.
func NewCrew() *Crew {
	return &Crew{
		MaxRounds:   DefaultMaxRounds,
		MaxHandoffs: DefaultMaxHandoffs,
	}
}
