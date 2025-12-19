// Package streaming provides event streaming functionality.
package streaming

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	goagents "github.com/taipm/go-agents"
)

// EventFormatter formats stream events for different outputs.
type EventFormatter interface {
	Format(event goagents.StreamEvent) ([]byte, error)
}

// JSONFormatter formats events as JSON.
type JSONFormatter struct{}

// Format formats an event as JSON.
func (f *JSONFormatter) Format(event goagents.StreamEvent) ([]byte, error) {
	return json.Marshal(event)
}

// SSEFormatter formats events for Server-Sent Events.
type SSEFormatter struct {
	jsonFormatter JSONFormatter
}

// Format formats an event as SSE.
func (f *SSEFormatter) Format(event goagents.StreamEvent) ([]byte, error) {
	data, err := f.jsonFormatter.Format(event)
	if err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf("data: %s\n\n", data)), nil
}

// Writer writes stream events to an io.Writer.
type Writer struct {
	writer    io.Writer
	formatter EventFormatter
}

// NewWriter creates a new event writer.
func NewWriter(w io.Writer, formatter EventFormatter) *Writer {
	if formatter == nil {
		formatter = &JSONFormatter{}
	}
	return &Writer{
		writer:    w,
		formatter: formatter,
	}
}

// NewSSEWriter creates a new SSE event writer.
func NewSSEWriter(w io.Writer) *Writer {
	return NewWriter(w, &SSEFormatter{})
}

// Write writes an event to the underlying writer.
func (w *Writer) Write(event goagents.StreamEvent) error {
	data, err := w.formatter.Format(event)
	if err != nil {
		return fmt.Errorf("failed to format event: %w", err)
	}

	_, err = w.writer.Write(data)
	if err != nil {
		return fmt.Errorf("failed to write event: %w", err)
	}

	return nil
}

// WriteEvent creates and writes an event.
func (w *Writer) WriteEvent(eventType, agent, content string) error {
	return w.Write(goagents.StreamEvent{
		Type:      eventType,
		Agent:     agent,
		Content:   content,
		Timestamp: time.Now(),
	})
}

// Collector collects stream events.
type Collector struct {
	events []goagents.StreamEvent
}

// NewCollector creates a new event collector.
func NewCollector() *Collector {
	return &Collector{
		events: make([]goagents.StreamEvent, 0),
	}
}

// Add adds an event to the collection.
func (c *Collector) Add(event goagents.StreamEvent) {
	c.events = append(c.events, event)
}

// Events returns all collected events.
func (c *Collector) Events() []goagents.StreamEvent {
	return c.events
}

// Clear removes all collected events.
func (c *Collector) Clear() {
	c.events = make([]goagents.StreamEvent, 0)
}

// Filter returns events matching the given type.
func (c *Collector) Filter(eventType string) []goagents.StreamEvent {
	var result []goagents.StreamEvent
	for _, e := range c.events {
		if e.Type == eventType {
			result = append(result, e)
		}
	}
	return result
}

// FilterByAgent returns events from the given agent.
func (c *Collector) FilterByAgent(agentName string) []goagents.StreamEvent {
	var result []goagents.StreamEvent
	for _, e := range c.events {
		if e.Agent == agentName {
			result = append(result, e)
		}
	}
	return result
}

// NewEvent creates a new stream event.
func NewEvent(eventType, agent, content string) goagents.StreamEvent {
	return goagents.StreamEvent{
		Type:      eventType,
		Agent:     agent,
		Content:   content,
		Timestamp: time.Now(),
	}
}

// NewEventWithMetadata creates a new stream event with metadata.
func NewEventWithMetadata(eventType, agent, content string, metadata interface{}) goagents.StreamEvent {
	return goagents.StreamEvent{
		Type:      eventType,
		Agent:     agent,
		Content:   content,
		Timestamp: time.Now(),
		Metadata:  metadata,
	}
}

// PrettyPrint formats an event for console output.
func PrettyPrint(event goagents.StreamEvent) string {
	var icon string
	switch event.Type {
	case goagents.EventAgentStart:
		icon = "🚀"
	case goagents.EventAgentResponse:
		icon = "💬"
	case goagents.EventToolStart:
		icon = "🔧"
	case goagents.EventToolResult:
		icon = "📊"
	case goagents.EventHandoff:
		icon = "🔄"
	case goagents.EventPause:
		icon = "⏸️"
	case goagents.EventComplete:
		icon = "✅"
	case goagents.EventError:
		icon = "❌"
	default:
		icon = "📌"
	}

	timestamp := event.Timestamp.Format("15:04:05")
	return fmt.Sprintf("[%s] %s [%s] %s: %s", timestamp, icon, event.Type, event.Agent, event.Content)
}

// Multiplexer sends events to multiple destinations.
type Multiplexer struct {
	destinations []chan<- goagents.StreamEvent
}

// NewMultiplexer creates a new event multiplexer.
func NewMultiplexer() *Multiplexer {
	return &Multiplexer{
		destinations: make([]chan<- goagents.StreamEvent, 0),
	}
}

// Add adds a destination channel.
func (m *Multiplexer) Add(ch chan<- goagents.StreamEvent) {
	m.destinations = append(m.destinations, ch)
}

// Send sends an event to all destinations.
func (m *Multiplexer) Send(event goagents.StreamEvent) {
	for _, ch := range m.destinations {
		select {
		case ch <- event:
		default:
			// Channel full, skip
		}
	}
}

// Close closes all destination channels.
func (m *Multiplexer) Close() {
	for _, ch := range m.destinations {
		close(ch)
	}
	m.destinations = nil
}
