// Package goagents provides a multi-agent orchestration framework for Go.
// It enables building autonomous AI teams that collaborate through intelligent routing and task execution.
package goagents

import (
	"context"
	"time"
)

// Message represents a conversation message.
type Message struct {
	Role    string `json:"role"`    // "system", "user", "assistant", "tool"
	Content string `json:"content"` // Message content
	Name    string `json:"name,omitempty"` // Optional name (for tool messages)
}

// Tool represents a function that can be called by an agent.
type Tool struct {
	Name        string                                                             // Tool name (e.g., "GetCPUUsage")
	Description string                                                             // Human-readable description
	Parameters  map[string]interface{}                                             // JSON schema for parameters
	Handler     func(ctx context.Context, args map[string]interface{}) (string, error) // Tool execution handler
}

// ToolCall represents a request to execute a tool.
type ToolCall struct {
	Name      string                 `json:"name"`      // Tool name
	Arguments map[string]interface{} `json:"arguments"` // Tool arguments
}

// Agent represents an AI agent with a specific role and capabilities.
type Agent struct {
	ID             string   // Unique identifier (e.g., "orchestrator")
	Name           string   // Display name
	Role           string   // Agent's responsibility
	Backstory      string   // Agent's persona/background
	Description    string   // Brief description
	Model          string   // LLM model to use (e.g., "gpt-4o-mini")
	SystemPrompt   string   // Custom system prompt (supports template variables)
	Tools          []*Tool  // Available tools
	Temperature    float64  // LLM temperature (0.0-1.0)
	IsTerminal     bool     // True if agent cannot hand off to others
	HandoffTargets []string // IDs of agents this can hand off to
}

// AgentResponse represents the response from an agent execution.
type AgentResponse struct {
	Content   string     // Agent's response text
	ToolCalls []ToolCall // Tool calls extracted from response
	Agent     *Agent     // The agent that generated this response
}

// Crew represents a group of agents working together.
type Crew struct {
	Agents      []*Agent       // All agents in the crew
	EntryPoint  string         // ID of the starting agent
	MaxRounds   int            // Max tool execution rounds per agent
	MaxHandoffs int            // Max agent-to-agent handoffs
	Routing     *RoutingConfig // Routing configuration
	Settings    CrewSettings   // Additional settings
}

// CrewSettings holds additional crew configuration.
type CrewSettings struct {
	TimeoutSeconds int    `yaml:"timeout_seconds" json:"timeout_seconds"`
	Language       string `yaml:"language" json:"language"`
	Organization   string `yaml:"organization" json:"organization"`
}

// RoutingConfig defines how agents route to each other.
type RoutingConfig struct {
	Signals        map[string][]RoutingSignal  `yaml:"signals" json:"signals"`                 // Per-agent routing signals
	Defaults       map[string]string           `yaml:"defaults" json:"defaults"`               // Default routing targets
	AgentBehaviors map[string]AgentBehavior    `yaml:"agent_behaviors" json:"agent_behaviors"` // Per-agent behaviors
}

// RoutingSignal defines a signal that triggers routing.
type RoutingSignal struct {
	Signal      string `yaml:"signal" json:"signal"`           // Signal text (e.g., "[ROUTE_EXECUTOR]")
	Target      string `yaml:"target" json:"target"`           // Target agent ID
	Description string `yaml:"description" json:"description"` // Human-readable description
}

// AgentBehavior defines how an agent behaves in routing.
type AgentBehavior struct {
	WaitForSignal bool `yaml:"wait_for_signal" json:"wait_for_signal"` // Must have explicit signal to route
	AutoRoute     bool `yaml:"auto_route" json:"auto_route"`           // Auto-route if no signal found
	IsTerminal    bool `yaml:"is_terminal" json:"is_terminal"`         // Cannot hand off
}

// StreamEvent represents an event during crew execution (for streaming).
type StreamEvent struct {
	Type      string      `json:"type"`      // Event type
	Agent     string      `json:"agent"`     // Agent ID/name
	Content   string      `json:"content"`   // Event content
	Timestamp time.Time   `json:"timestamp"` // Event timestamp
	Metadata  interface{} `json:"metadata,omitempty"` // Additional data
}

// Stream event types
const (
	EventAgentStart    = "agent_start"
	EventAgentResponse = "agent_response"
	EventToolStart     = "tool_start"
	EventToolResult    = "tool_result"
	EventHandoff       = "handoff"
	EventPause         = "pause"
	EventComplete      = "complete"
	EventError         = "error"
)

// ExecutionResult represents the final result of crew execution.
type ExecutionResult struct {
	Success      bool           // Whether execution completed successfully
	FinalAgent   *Agent         // The final agent that responded
	Response     string         // Final response content
	History      []Message      // Full conversation history
	HandoffCount int            // Number of agent handoffs
	RoundCount   int            // Number of tool execution rounds
	Events       []StreamEvent  // All events during execution
	Error        error          // Error if execution failed
}

// Provider represents an LLM provider interface.
type Provider interface {
	// Complete sends a completion request to the LLM.
	Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)
}

// CompletionRequest represents a request to an LLM provider.
type CompletionRequest struct {
	Model       string    // Model to use
	Messages    []Message // Conversation messages
	Tools       []*Tool   // Available tools
	Temperature float64   // Temperature setting
}

// CompletionResponse represents a response from an LLM provider.
type CompletionResponse struct {
	Content   string     // Response content
	ToolCalls []ToolCall // Tool calls in response
}

// Option is a function that configures a component.
type Option func(interface{})

// Default values
const (
	DefaultMaxRounds   = 10
	DefaultMaxHandoffs = 5
	DefaultModel       = "gpt-4o-mini"
	DefaultTemperature = 0.7
	DefaultTimeout     = 300 // seconds
)
