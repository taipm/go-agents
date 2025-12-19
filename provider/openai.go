// Package provider provides LLM provider implementations.
package provider

import (
	"context"
	"encoding/json"
	"fmt"

	goagents "github.com/taipm/go-agents"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

// OpenAIProvider implements the Provider interface for OpenAI.
type OpenAIProvider struct {
	client *openai.Client
}

// NewOpenAI creates a new OpenAI provider.
func NewOpenAI(apiKey string) *OpenAIProvider {
	client := openai.NewClient(option.WithAPIKey(apiKey))
	return &OpenAIProvider{client: client}
}

// Complete sends a completion request to OpenAI.
func (p *OpenAIProvider) Complete(ctx context.Context, req goagents.CompletionRequest) (*goagents.CompletionResponse, error) {
	// Convert messages to OpenAI format
	messages := make([]openai.ChatCompletionMessageParamUnion, 0, len(req.Messages))
	for _, msg := range req.Messages {
		switch msg.Role {
		case "system":
			messages = append(messages, openai.SystemMessage(msg.Content))
		case "user":
			messages = append(messages, openai.UserMessage(msg.Content))
		case "assistant":
			messages = append(messages, openai.AssistantMessage(msg.Content))
		}
	}

	// Build parameters
	params := openai.ChatCompletionNewParams{
		Model:       openai.F(openai.ChatModel(req.Model)),
		Messages:    openai.F(messages),
		Temperature: openai.F(req.Temperature),
	}

	// Add tools if available
	if len(req.Tools) > 0 {
		tools := make([]openai.ChatCompletionToolParam, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, openai.ChatCompletionToolParam{
				Type: openai.F(openai.ChatCompletionToolTypeFunction),
				Function: openai.F(openai.FunctionDefinitionParam{
					Name:        openai.F(tool.Name),
					Description: openai.F(tool.Description),
					Parameters:  openai.F(openai.FunctionParameters(tool.Parameters)),
				}),
			})
		}
		params.Tools = openai.F(tools)
	}

	// Call OpenAI API
	resp, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("openai completion failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	content := choice.Message.Content

	// Extract tool calls
	var toolCalls []goagents.ToolCall
	for _, tc := range choice.Message.ToolCalls {
		toolCalls = append(toolCalls, goagents.ToolCall{
			Name:      tc.Function.Name,
			Arguments: parseArguments(tc.Function.Arguments),
		})
	}

	return &goagents.CompletionResponse{
		Content:   content,
		ToolCalls: toolCalls,
	}, nil
}

// parseArguments parses JSON arguments into a map.
func parseArguments(args string) map[string]interface{} {
	result := make(map[string]interface{})
	if args == "" || args == "{}" {
		return result
	}

	if err := json.Unmarshal([]byte(args), &result); err != nil {
		return make(map[string]interface{})
	}
	return result
}
