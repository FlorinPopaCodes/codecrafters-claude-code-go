package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	if apiKey == "" {
		panic("Env variable OPENROUTER_API_KEY not found")
	}

	client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))

	messages := []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}

	tools := []openai.ChatCompletionToolUnionParam{
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: shared.FunctionDefinitionParam{
					Name:        "Read",
					Description: openai.String("Read and return the contents of a file"),
					Parameters: openai.FunctionParameters{
						"type":     "object",
						"required": []string{"file_path"},
						"properties": map[string]any{
							"file_path": map[string]any{
								"type":        "string",
								"description": "The path to the file to read",
							},
						},
					},
				},
				Type: "function",
			},
		},
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: shared.FunctionDefinitionParam{
					Name:        "Write",
					Description: openai.String("Write content to a file"),
					Parameters: openai.FunctionParameters{
						"type":     "object",
						"required": []string{"file_path", "content"},
						"properties": map[string]any{
							"file_path": map[string]any{
								"type":        "string",
								"description": "The path of the file to write to",
							},
							"content": map[string]any{
								"type":        "string",
								"description": "The content to write to the file",
							},
						},
					},
				},
				Type: "function",
			},
		},
		{
			OfFunction: &openai.ChatCompletionFunctionToolParam{
				Function: shared.FunctionDefinitionParam{
					Name:        "RunBashCommand",
					Description: openai.String("Execute a shell command"),
					Parameters: openai.FunctionParameters{
						"type":     "object",
						"required": []string{"command"},
						"properties": map[string]any{
							"command": map[string]any{
								"type":        "string",
								"description": "The command to execute",
							},
						},
					},
				},
				Type: "function",
			},
		},
	}

	for {
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: messages,
				Tools:    tools,
			},
		)

		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}

		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}

		if len(resp.Choices[0].Message.ToolCalls) == 0 {
			fmt.Fprintln(os.Stdout, resp.Choices[0].Message.Content)
			break
		}

		messages = append(messages, resp.Choices[0].Message.ToParam())
		toolCall := resp.Choices[0].Message.ToolCalls[0]

		var result string
		switch toolCall.Function.Name {
		case "Read":
			result = handleRead(toolCall)
		case "Write":
			result = handleWrite(toolCall)
		case "RunBashCommand":
			result = handleBash(toolCall)
		}

		messages = append(messages, openai.ToolMessage(result, toolCall.ID))
	}

}

func handleRead(toolCall openai.ChatCompletionMessageToolCallUnion) string {
	var arguments struct {
		FilePath string `json:"file_path"`
	}

	err := json.Unmarshal([]byte(toolCall.Function.Arguments), &arguments)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}

	result, err := os.ReadFile(arguments.FilePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}
	return string(result)
}

func handleWrite(toolCall openai.ChatCompletionMessageToolCallUnion) string {
	var arguments struct {
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
	}

	err := json.Unmarshal([]byte(toolCall.Function.Arguments), &arguments)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}

	err = os.WriteFile(arguments.FilePath, []byte(arguments.Content), 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}

	return "File written successfully"
}

func handleBash(toolCall openai.ChatCompletionMessageToolCallUnion) string {
	var arguments struct {
		Command string `json:"command"`
	}

	err := json.Unmarshal([]byte(toolCall.Function.Arguments), &arguments)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}

	result, err := exec.Command("sh", "-c", arguments.Command).CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}

	return string(result)
}
