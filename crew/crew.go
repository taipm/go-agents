// Package crew provides multi-agent orchestration functionality.
package crew

import (
	"context"
	"fmt"
	"strings"
	"time"

	goagents "github.com/taipm/go-agents"
	"github.com/taipm/go-agents/agent"
)

// Executor orchestrates the execution of a crew of agents.
type Executor struct {
	crew       *goagents.Crew
	executor   *agent.Executor
	entryAgent *goagents.Agent
	history    []goagents.Message
	events     []goagents.StreamEvent
	eventCh    chan goagents.StreamEvent // Channel for streaming events
}

// NewExecutor creates a new crew executor.
func NewExecutor(crew *goagents.Crew, provider goagents.Provider) (*Executor, error) {
	if crew == nil {
		return nil, fmt.Errorf("crew cannot be nil")
	}

	// Find entry agent
	var entryAgent *goagents.Agent
	for _, a := range crew.Agents {
		if a.ID == crew.EntryPoint {
			entryAgent = a
			break
		}
	}

	if entryAgent == nil {
		if len(crew.Agents) > 0 {
			entryAgent = crew.Agents[0]
		} else {
			return nil, fmt.Errorf("no agents in crew")
		}
	}

	// Apply defaults
	if crew.MaxRounds <= 0 {
		crew.MaxRounds = goagents.DefaultMaxRounds
	}
	if crew.MaxHandoffs <= 0 {
		crew.MaxHandoffs = goagents.DefaultMaxHandoffs
	}

	return &Executor{
		crew:       crew,
		executor:   agent.NewExecutor(provider),
		entryAgent: entryAgent,
		history:    make([]goagents.Message, 0),
		events:     make([]goagents.StreamEvent, 0),
	}, nil
}

// Execute runs the crew with the given input.
func (e *Executor) Execute(ctx context.Context, input string) (*goagents.ExecutionResult, error) {
	// Add user input to history
	e.history = append(e.history, goagents.Message{
		Role:    "user",
		Content: input,
	})

	currentAgent := e.entryAgent
	handoffCount := 0
	roundCount := 0

	var lastResponse *goagents.AgentResponse

	for {
		select {
		case <-ctx.Done():
			return e.buildResult(lastResponse, handoffCount, roundCount, ctx.Err()), ctx.Err()
		default:
		}

		// Emit agent start event
		e.emitEvent(goagents.EventAgentStart, currentAgent.Name, fmt.Sprintf("Agent %s starting", currentAgent.Name))

		// Execute agent
		response, err := e.executor.Execute(ctx, currentAgent, input, e.history)
		if err != nil {
			e.emitEvent(goagents.EventError, currentAgent.Name, err.Error())
			return e.buildResult(response, handoffCount, roundCount, err), err
		}

		lastResponse = response

		// Add response to history
		e.history = append(e.history, goagents.Message{
			Role:    "assistant",
			Content: response.Content,
		})

		// Emit response event
		e.emitEvent(goagents.EventAgentResponse, currentAgent.Name, response.Content)

		// Handle tool calls
		if len(response.ToolCalls) > 0 {
			for _, call := range response.ToolCalls {
				e.emitEvent(goagents.EventToolStart, currentAgent.Name, fmt.Sprintf("Executing %s", call.Name))
			}

			results, toolEvents := agent.ExecuteTools(ctx, response.ToolCalls, currentAgent.Tools)
			e.events = append(e.events, toolEvents...)

			// Send tool events to channel if streaming
			if e.eventCh != nil {
				for _, ev := range toolEvents {
					select {
					case e.eventCh <- ev:
					case <-ctx.Done():
						return e.buildResult(response, handoffCount, roundCount, ctx.Err()), ctx.Err()
					}
				}
			}

			// Add tool results to history
			e.history = append(e.history, goagents.Message{
				Role:    "user",
				Content: results,
			})

			roundCount++
			if roundCount >= e.crew.MaxRounds {
				e.emitEvent(goagents.EventComplete, currentAgent.Name, "Max rounds reached")
				return e.buildResult(response, handoffCount, roundCount, nil), nil
			}

			// Continue with same agent to process tool results
			input = results
			continue
		}

		// Check if agent is terminal
		if currentAgent.IsTerminal || e.isTerminalAgent(currentAgent.ID) {
			e.emitEvent(goagents.EventComplete, currentAgent.Name, "Terminal agent reached")
			return e.buildResult(response, handoffCount, roundCount, nil), nil
		}

		// Check for routing signal
		nextAgent := e.findNextAgentBySignal(currentAgent, response.Content)
		if nextAgent != nil {
			e.emitEvent(goagents.EventHandoff, currentAgent.Name, fmt.Sprintf("Routing to %s", nextAgent.Name))
			handoffCount++
			if handoffCount >= e.crew.MaxHandoffs {
				e.emitEvent(goagents.EventComplete, currentAgent.Name, "Max handoffs reached")
				return e.buildResult(response, handoffCount, roundCount, nil), nil
			}
			currentAgent = nextAgent
			input = response.Content
			continue
		}

		// Check agent behavior
		behavior := e.getAgentBehavior(currentAgent.ID)
		if behavior.WaitForSignal {
			e.emitEvent(goagents.EventPause, currentAgent.Name, "Waiting for signal")
			return e.buildResult(response, handoffCount, roundCount, nil), nil
		}

		// Auto-route or find next agent
		nextAgent = e.findNextAgent(currentAgent)
		if nextAgent == nil {
			e.emitEvent(goagents.EventComplete, currentAgent.Name, "No next agent found")
			return e.buildResult(response, handoffCount, roundCount, nil), nil
		}

		e.emitEvent(goagents.EventHandoff, currentAgent.Name, fmt.Sprintf("Auto-routing to %s", nextAgent.Name))
		handoffCount++
		if handoffCount >= e.crew.MaxHandoffs {
			return e.buildResult(response, handoffCount, roundCount, nil), nil
		}

		currentAgent = nextAgent
		input = response.Content
	}
}

// ExecuteStream runs the crew and streams events to a channel.
func (e *Executor) ExecuteStream(ctx context.Context, input string) (<-chan goagents.StreamEvent, <-chan *goagents.ExecutionResult) {
	eventCh := make(chan goagents.StreamEvent, 100)
	resultCh := make(chan *goagents.ExecutionResult, 1)

	go func() {
		defer close(eventCh)
		defer close(resultCh)

		// Set event channel for streaming
		e.eventCh = eventCh

		result, err := e.Execute(ctx, input)
		if err != nil && result == nil {
			result = &goagents.ExecutionResult{
				Success: false,
				Error:   err,
				Events:  e.events,
			}
		}

		// Clear event channel
		e.eventCh = nil

		select {
		case resultCh <- result:
		case <-ctx.Done():
		}
	}()

	return eventCh, resultCh
}

// emitEvent adds an event to the events list and sends to channel if streaming.
func (e *Executor) emitEvent(eventType, agentName, content string) {
	event := goagents.StreamEvent{
		Type:      eventType,
		Agent:     agentName,
		Content:   content,
		Timestamp: time.Now(),
	}
	e.events = append(e.events, event)

	// Send to channel if streaming
	if e.eventCh != nil {
		select {
		case e.eventCh <- event:
		default:
			// Channel full, skip
		}
	}
}

// buildResult creates an ExecutionResult from the current state.
func (e *Executor) buildResult(response *goagents.AgentResponse, handoffs, rounds int, err error) *goagents.ExecutionResult {
	result := &goagents.ExecutionResult{
		Success:      err == nil,
		HandoffCount: handoffs,
		RoundCount:   rounds,
		History:      e.history,
		Events:       e.events,
		Error:        err,
	}

	if response != nil {
		result.FinalAgent = response.Agent
		result.Response = response.Content
	}

	return result
}

// findNextAgentBySignal finds the next agent based on routing signals.
func (e *Executor) findNextAgentBySignal(current *goagents.Agent, content string) *goagents.Agent {
	if e.crew.Routing == nil {
		return nil
	}

	signals, exists := e.crew.Routing.Signals[current.ID]
	if !exists {
		return nil
	}

	for _, sig := range signals {
		if strings.Contains(content, sig.Signal) && sig.Target != "" {
			return e.findAgentByID(sig.Target)
		}
	}

	return nil
}

// getAgentBehavior returns the behavior configuration for an agent.
func (e *Executor) getAgentBehavior(agentID string) goagents.AgentBehavior {
	if e.crew.Routing == nil || e.crew.Routing.AgentBehaviors == nil {
		return goagents.AgentBehavior{}
	}

	if behavior, exists := e.crew.Routing.AgentBehaviors[agentID]; exists {
		return behavior
	}

	return goagents.AgentBehavior{}
}

// isTerminalAgent checks if an agent is marked as terminal in config.
func (e *Executor) isTerminalAgent(agentID string) bool {
	behavior := e.getAgentBehavior(agentID)
	return behavior.IsTerminal
}

// findNextAgent finds the next agent for handoff.
func (e *Executor) findNextAgent(current *goagents.Agent) *goagents.Agent {
	// Check default routing
	if e.crew.Routing != nil && e.crew.Routing.Defaults != nil {
		if target, exists := e.crew.Routing.Defaults[current.ID]; exists && target != "" {
			return e.findAgentByID(target)
		}
	}

	// Check handoff targets
	if len(current.HandoffTargets) > 0 {
		return e.findAgentByID(current.HandoffTargets[0])
	}

	// Find any non-current agent
	for _, a := range e.crew.Agents {
		if a.ID != current.ID {
			return a
		}
	}

	return nil
}

// findAgentByID finds an agent by its ID.
func (e *Executor) findAgentByID(id string) *goagents.Agent {
	for _, a := range e.crew.Agents {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// GetHistory returns the conversation history.
func (e *Executor) GetHistory() []goagents.Message {
	return e.history
}

// GetEvents returns all events from the execution.
func (e *Executor) GetEvents() []goagents.StreamEvent {
	return e.events
}

// Reset clears the history and events for a new execution.
func (e *Executor) Reset() {
	e.history = make([]goagents.Message, 0)
	e.events = make([]goagents.StreamEvent, 0)
}
