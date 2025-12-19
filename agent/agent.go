// Package agent provides agent execution functionality.
package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	goagents "github.com/taipm/go-agents"
)

// Executor handles agent execution.
type Executor struct {
	provider goagents.Provider
}

// NewExecutor creates a new agent executor.
func NewExecutor(provider goagents.Provider) *Executor {
	return &Executor{provider: provider}
}

// Execute runs an agent with the given input and history.
func (e *Executor) Execute(ctx context.Context, agent *goagents.Agent, input string, history []goagents.Message) (*goagents.AgentResponse, error) {
	// Build messages for the LLM
	messages := e.buildMessages(agent, input, history)

	// Create completion request
	req := goagents.CompletionRequest{
		Model:       agent.Model,
		Messages:    messages,
		Tools:       agent.Tools,
		Temperature: agent.Temperature,
	}

	// Apply defaults
	if req.Model == "" {
		req.Model = goagents.DefaultModel
	}
	if req.Temperature == 0 {
		req.Temperature = goagents.DefaultTemperature
	}

	// Call the provider
	resp, err := e.provider.Complete(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("provider completion failed: %w", err)
	}

	// Extract tool calls from response if provider didn't parse them
	toolCalls := resp.ToolCalls
	if len(toolCalls) == 0 && len(agent.Tools) > 0 {
		toolCalls = extractToolCalls(resp.Content, agent.Tools)
	}

	return &goagents.AgentResponse{
		Content:   resp.Content,
		ToolCalls: toolCalls,
		Agent:     agent,
	}, nil
}

// buildMessages constructs the message list for the LLM.
func (e *Executor) buildMessages(agent *goagents.Agent, input string, history []goagents.Message) []goagents.Message {
	messages := make([]goagents.Message, 0, len(history)+2)

	// Add system prompt
	systemPrompt := BuildSystemPrompt(agent)
	messages = append(messages, goagents.Message{
		Role:    "system",
		Content: systemPrompt,
	})

	// Add history
	messages = append(messages, history...)

	// Add current input if not empty and not already in history
	if input != "" {
		// Check if input is already the last user message
		addInput := true
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Role == "user" {
				if history[i].Content == input {
					addInput = false
				}
				break
			}
		}
		if addInput {
			messages = append(messages, goagents.Message{
				Role:    "user",
				Content: input,
			})
		}
	}

	return messages
}

// BuildSystemPrompt constructs the system prompt for an agent.
func BuildSystemPrompt(agent *goagents.Agent) string {
	// Use custom system prompt if provided
	if agent.SystemPrompt != "" {
		return processTemplate(agent.SystemPrompt, agent)
	}

	// Build generic system prompt
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("You are %s.\n\n", agent.Name))

	if agent.Role != "" {
		sb.WriteString(fmt.Sprintf("Role: %s\n\n", agent.Role))
	}

	if agent.Backstory != "" {
		sb.WriteString(fmt.Sprintf("Background:\n%s\n\n", agent.Backstory))
	}

	if agent.Description != "" {
		sb.WriteString(fmt.Sprintf("Description: %s\n\n", agent.Description))
	}

	// Add tool information
	if len(agent.Tools) > 0 {
		sb.WriteString("Available Tools:\n")
		for _, tool := range agent.Tools {
			sb.WriteString(fmt.Sprintf("- %s: %s\n", tool.Name, tool.Description))
		}
		sb.WriteString("\nTo use a tool, write: ToolName(arg1, arg2)\n")
		sb.WriteString("Example: PingHost(192.168.1.1)\n\n")
	}

	if agent.IsTerminal {
		sb.WriteString("You are a terminal agent. Provide complete responses without routing to other agents.\n")
	}

	return sb.String()
}

// processTemplate replaces template variables in the system prompt.
func processTemplate(template string, agent *goagents.Agent) string {
	replacements := map[string]string{
		"{{name}}":        agent.Name,
		"{{role}}":        agent.Role,
		"{{backstory}}":   agent.Backstory,
		"{{description}}": agent.Description,
	}

	result := template
	for placeholder, value := range replacements {
		result = strings.ReplaceAll(result, placeholder, value)
	}

	return result
}

// extractToolCalls extracts tool calls from response text.
func extractToolCalls(content string, tools []*goagents.Tool) []goagents.ToolCall {
	var calls []goagents.ToolCall

	for _, tool := range tools {
		// Pattern: ToolName(args) or ToolName()
		pattern := regexp.MustCompile(fmt.Sprintf(`%s\s*\(([^)]*)\)`, regexp.QuoteMeta(tool.Name)))
		matches := pattern.FindAllStringSubmatch(content, -1)

		for _, match := range matches {
			args := parseToolArguments(match[1], tool)
			calls = append(calls, goagents.ToolCall{
				Name:      tool.Name,
				Arguments: args,
			})
		}
	}

	return calls
}

// parseToolArguments parses tool arguments from a string.
func parseToolArguments(argsStr string, tool *goagents.Tool) map[string]interface{} {
	args := make(map[string]interface{})

	if argsStr == "" {
		return args
	}

	// Split by comma, respecting quotes
	parts := splitArgs(argsStr)

	// Get required parameters in order
	var paramNames []string
	if props, ok := tool.Parameters["properties"].(map[string]interface{}); ok {
		// First add required params
		if required, ok := tool.Parameters["required"].([]string); ok {
			paramNames = append(paramNames, required...)
		}
		// Then add remaining params
		for name := range props {
			found := false
			for _, p := range paramNames {
				if p == name {
					found = true
					break
				}
			}
			if !found {
				paramNames = append(paramNames, name)
			}
		}
	}

	// Map positional args to named params
	for i, part := range parts {
		value := strings.TrimSpace(part)
		value = strings.Trim(value, `"'`)

		if i < len(paramNames) {
			args[paramNames[i]] = value
		} else {
			args[fmt.Sprintf("arg%d", i)] = value
		}
	}

	return args
}

// splitArgs splits arguments respecting quotes.
func splitArgs(s string) []string {
	var result []string
	var current strings.Builder
	inQuotes := false
	quoteChar := rune(0)

	for _, r := range s {
		switch {
		case (r == '"' || r == '\'') && !inQuotes:
			inQuotes = true
			quoteChar = r
		case r == quoteChar && inQuotes:
			inQuotes = false
			quoteChar = 0
		case r == ',' && !inQuotes:
			if current.Len() > 0 {
				result = append(result, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		result = append(result, current.String())
	}

	return result
}

// ExecuteTool executes a tool call and returns the result.
func ExecuteTool(ctx context.Context, call goagents.ToolCall, tools []*goagents.Tool) (string, error) {
	for _, tool := range tools {
		if tool.Name == call.Name {
			if tool.Handler == nil {
				return "", fmt.Errorf("tool %s has no handler", call.Name)
			}
			return tool.Handler(ctx, call.Arguments)
		}
	}
	return "", fmt.Errorf("tool not found: %s", call.Name)
}

// ExecuteTools executes multiple tool calls and returns formatted results.
func ExecuteTools(ctx context.Context, calls []goagents.ToolCall, tools []*goagents.Tool) (string, []goagents.StreamEvent) {
	var sb strings.Builder
	var events []goagents.StreamEvent

	sb.WriteString("[TOOL EXECUTION RESULTS]\n\n")

	for _, call := range calls {
		result, err := ExecuteTool(ctx, call, tools)

		var status, output string
		if err != nil {
			status = "error"
			output = err.Error()
		} else {
			status = "success"
			output = result
		}

		sb.WriteString(fmt.Sprintf("%s:\n  Status: %s\n  Output: %s\n\n", call.Name, status, output))

		events = append(events, goagents.StreamEvent{
			Type:    goagents.EventToolResult,
			Content: fmt.Sprintf("%s: %s", call.Name, output),
		})
	}

	sb.WriteString("[END RESULTS]")

	return sb.String(), events
}
