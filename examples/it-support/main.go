// Package main provides an example IT Support crew implementation using go-agents.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	goagents "github.com/taipm/go-agents"
	"github.com/taipm/go-agents/config"
	"github.com/taipm/go-agents/crew"
	"github.com/taipm/go-agents/provider"
	"github.com/taipm/go-agents/server"
	"github.com/taipm/go-agents/streaming"
	"github.com/joho/godotenv"
)

func main() {
	// Parse flags
	serverMode := flag.Bool("server", false, "Run in HTTP server mode")
	port := flag.String("port", "8080", "Server port")
	configDir := flag.String("config", "./config", "Configuration directory")
	flag.Parse()

	// Load environment variables
	if err := godotenv.Load(); err != nil {
		fmt.Println("Warning: .env file not found")
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		fmt.Println("Error: OPENAI_API_KEY environment variable is required")
		os.Exit(1)
	}

	// Load crew configuration
	crewInstance, err := config.LoadFromPath(*configDir, ITSupportTools())
	if err != nil {
		fmt.Printf("Error loading configuration: %v\n", err)
		os.Exit(1)
	}

	// Create provider
	openaiProvider := provider.NewOpenAI(apiKey)

	if *serverMode {
		runServer(crewInstance, openaiProvider, *port)
	} else {
		runInteractive(crewInstance, openaiProvider)
	}
}

func runServer(c *goagents.Crew, p goagents.Provider, port string) {
	srv := server.NewServer(c, p, ":"+port)
	srv.WithMiddleware(server.CORSMiddleware)
	srv.WithMiddleware(server.LoggingMiddleware)

	fmt.Printf("Starting server on port %s...\n", port)
	fmt.Printf("Endpoints:\n")
	fmt.Printf("  POST /api/crew/execute  - Execute crew (JSON response)\n")
	fmt.Printf("  POST /api/crew/stream   - Execute crew (SSE stream)\n")
	fmt.Printf("  GET  /health            - Health check\n")

	if err := srv.Start(); err != nil {
		fmt.Printf("Server error: %v\n", err)
		os.Exit(1)
	}
}

func runInteractive(c *goagents.Crew, p goagents.Provider) {
	fmt.Println("=== IT Support Crew ===")
	fmt.Println("Type your question or 'quit' to exit")
	fmt.Println()

	executor, err := crew.NewExecutor(c, p)
	if err != nil {
		fmt.Printf("Error creating executor: %v\n", err)
		os.Exit(1)
	}

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("You: ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}
		if input == "quit" || input == "exit" {
			fmt.Println("Goodbye!")
			break
		}

		ctx := context.Background()
		eventCh, resultCh := executor.ExecuteStream(ctx, input)

		// Print events as they arrive
		for {
			select {
			case event, ok := <-eventCh:
				if !ok {
					eventCh = nil
					continue
				}
				fmt.Println(streaming.PrettyPrint(event))

			case result, ok := <-resultCh:
				if !ok {
					resultCh = nil
					continue
				}
				if result.Error != nil {
					fmt.Printf("Error: %v\n", result.Error)
				} else {
					fmt.Printf("\n=== Final Response ===\n%s\n\n", result.Response)
				}
			}

			if eventCh == nil && resultCh == nil {
				break
			}
		}

		// Reset for next conversation
		executor.Reset()
	}
}
