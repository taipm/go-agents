# go-agents

A multi-agent orchestration framework for Go, inspired by CrewAI.

## Features

- **Multi-Agent Orchestration**: Build teams of AI agents that collaborate through intelligent routing
- **Configuration-Driven**: Define agents, routing rules, and behaviors in YAML
- **Signal-Based Routing**: Explicit routing signals prevent unpredictable LLM behavior
- **Tool Integration**: Easy-to-define tools with handlers
- **Streaming Support**: Real-time event streaming via SSE
- **HTTP Server**: Built-in HTTP server for API access

## Installation

```bash
go get github.com/go-agents/go-agents
```

## Quick Start

### 1. Define Your Tools

```go
package main

import (
    "context"
    goagents "github.com/go-agents/go-agents"
)

func MyTools() []*goagents.Tool {
    return []*goagents.Tool{
        {
            Name:        "GetWeather",
            Description: "Get current weather for a location",
            Parameters: map[string]interface{}{
                "type": "object",
                "properties": map[string]interface{}{
                    "location": map[string]interface{}{
                        "type":        "string",
                        "description": "City name",
                    },
                },
                "required": []string{"location"},
            },
            Handler: func(ctx context.Context, args map[string]interface{}) (string, error) {
                location := args["location"].(string)
                return "Sunny, 25°C in " + location, nil
            },
        },
    }
}
```

### 2. Create Configuration

**config/crew.yaml:**
```yaml
version: "1.0"
entry_point: orchestrator

agents:
  - orchestrator
  - worker

routing:
  signals:
    orchestrator:
      - signal: "[ROUTE_WORKER]"
        target: worker
    worker:
      - signal: "[COMPLETE]"
        target: null

  agent_behaviors:
    orchestrator:
      wait_for_signal: true
    worker:
      is_terminal: true
```

**config/agents/orchestrator.yaml:**
```yaml
id: orchestrator
name: Orchestrator
role: Request Router
model: gpt-4o-mini
temperature: 0.7

system_prompt: |
  You are a request router. Analyze requests and route them.
  End your response with [ROUTE_WORKER] to hand off.
```

**config/agents/worker.yaml:**
```yaml
id: worker
name: Worker
role: Task Executor
model: gpt-4o-mini
is_terminal: true

tools:
  - GetWeather

system_prompt: |
  You are a worker agent. Use your tools to complete tasks.
```

### 3. Run the Crew

```go
package main

import (
    "context"
    "fmt"

    "github.com/go-agents/go-agents/config"
    "github.com/go-agents/go-agents/crew"
    "github.com/go-agents/go-agents/provider"
)

func main() {
    // Load configuration
    c, err := config.LoadFromPath("./config", MyTools())
    if err != nil {
        panic(err)
    }

    // Create provider
    p := provider.NewOpenAI("your-api-key")

    // Create executor
    executor, err := crew.NewExecutor(c, p)
    if err != nil {
        panic(err)
    }

    // Execute
    result, err := executor.Execute(context.Background(), "What's the weather in Tokyo?")
    if err != nil {
        panic(err)
    }

    fmt.Println(result.Response)
}
```

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                        go-agents                              │
├──────────────────────────────────────────────────────────────┤
│  types.go       - Core data structures                       │
│  agent/         - Agent execution                             │
│  crew/          - Multi-agent orchestration                   │
│  config/        - YAML configuration loading                  │
│  provider/      - LLM provider implementations                │
│  streaming/     - Event streaming                             │
│  server/        - HTTP server                                 │
└──────────────────────────────────────────────────────────────┘
```

## Core Concepts

### Agents

Agents are AI entities with specific roles, tools, and behaviors:

```go
type Agent struct {
    ID             string   // Unique identifier
    Name           string   // Display name
    Role           string   // Agent's responsibility
    Model          string   // LLM model (e.g., "gpt-4o-mini")
    Tools          []*Tool  // Available tools
    IsTerminal     bool     // Cannot hand off
    HandoffTargets []string // Agents this can hand off to
    SystemPrompt   string   // Custom instructions
}
```

### Routing Signals

Signals are explicit markers that trigger routing decisions:

```yaml
routing:
  signals:
    orchestrator:
      - signal: "[ROUTE_WORKER]"
        target: worker
```

When an agent includes `[ROUTE_WORKER]` in its response, the framework routes to the worker agent.

### Agent Behaviors

Configure how agents behave in the routing flow:

```yaml
agent_behaviors:
  orchestrator:
    wait_for_signal: true   # Must emit signal to route
    auto_route: false       # Don't auto-route without signal
  executor:
    is_terminal: true       # Cannot hand off, ends flow
```

### Tools

Tools are functions agents can call:

```go
type Tool struct {
    Name        string
    Description string
    Parameters  map[string]interface{} // JSON Schema
    Handler     func(ctx context.Context, args map[string]interface{}) (string, error)
}
```

## HTTP Server

Run as an HTTP server for API access:

```go
srv := server.NewServer(crew, provider, ":8080")
srv.WithMiddleware(server.CORSMiddleware)
srv.Start()
```

**Endpoints:**
- `POST /api/crew/execute` - Execute (JSON response)
- `POST /api/crew/stream` - Execute (SSE stream)
- `GET /health` - Health check

## Streaming

Stream execution events in real-time:

```go
eventCh, resultCh := executor.ExecuteStream(ctx, "Hello")

for event := range eventCh {
    fmt.Println(streaming.PrettyPrint(event))
}

result := <-resultCh
```

Event types:
- `agent_start` - Agent starting
- `agent_response` - Agent response
- `tool_start` - Tool executing
- `tool_result` - Tool result
- `handoff` - Agent handoff
- `complete` - Execution complete
- `error` - Error occurred

## Example: IT Support Crew

See [examples/it-support](examples/it-support) for a complete example with:
- 3 agents (Orchestrator, Clarifier, Executor)
- 10 IT diagnostic tools
- Signal-based routing
- Interactive CLI and HTTP server modes

## Configuration Reference

### crew.yaml

```yaml
version: "1.0"
description: "Crew description"
entry_point: orchestrator

agents:
  - agent_id_1
  - agent_id_2

settings:
  max_handoffs: 5
  max_rounds: 10
  timeout_seconds: 300

routing:
  signals:
    agent_id:
      - signal: "[SIGNAL]"
        target: target_agent

  defaults:
    agent_id: default_target

  agent_behaviors:
    agent_id:
      wait_for_signal: true
      auto_route: false
      is_terminal: false
```

### agents/*.yaml

```yaml
id: unique_id
name: Display Name
role: Agent Role
backstory: |
  Agent background story...

model: gpt-4o-mini
temperature: 0.7
is_terminal: false

tools:
  - ToolName1
  - ToolName2

handoff_targets:
  - other_agent

system_prompt: |
  Custom instructions...
  Template variables: {{name}}, {{role}}, {{backstory}}, {{description}}
```

## License

MIT License
