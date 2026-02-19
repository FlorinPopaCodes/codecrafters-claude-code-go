package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
	"github.com/openai/openai-go/v3/shared/constant"
)

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	//if prompt == "" {
	//	prompt = "What is the content of apple.py? Print exact file contents without backticks."
	//}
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

	for {
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: messages,
				Tools: []openai.ChatCompletionToolUnionParam{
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
						OfCustom: nil,
					},
				},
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
		} else {

			responseMessages := []openai.ChatCompletionMessageParamUnion{
				{
					OfAssistant: &openai.ChatCompletionAssistantMessageParam{
						Content: openai.ChatCompletionAssistantMessageParamContentUnion{
							OfString: openai.String(resp.Choices[0].Message.Content),
						},
						ToolCalls: []openai.ChatCompletionMessageToolCallUnionParam{
							{
								OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
									ID: resp.Choices[0].Message.ToolCalls[0].ID,
									Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
										Arguments: resp.Choices[0].Message.ToolCalls[0].Function.Arguments,
										Name:      resp.Choices[0].Message.ToolCalls[0].Function.Name,
									},
									Type: constant.Function(resp.Choices[0].Message.ToolCalls[0].Type),
								},
							},
						},
					},
				},
			}

			messages = append(messages, responseMessages...)

			if resp.Choices[0].Message.ToolCalls[0].Function.Name == "Read" {
				var arguments struct {
					FilePath string `json:"file_path"`
				}

				err := json.Unmarshal([]byte(resp.Choices[0].Message.ToolCalls[0].Function.Arguments), &arguments)
				if err != nil {
					fmt.Fprintf(os.Stderr, "error: %v\n", err)
				}

				dat, err := os.ReadFile(arguments.FilePath)
				if err != nil {
					fmt.Fprintf(os.Stderr, "error: %v\n", err)
				}

				toolMessages := []openai.ChatCompletionMessageParamUnion{
					{
						OfTool: &openai.ChatCompletionToolMessageParam{
							Content: openai.ChatCompletionToolMessageParamContentUnion{
								OfString: openai.String(string(dat)),
							},
							ToolCallID: resp.Choices[0].Message.ToolCalls[0].ID,
						},
					},
				}

				messages = append(messages, toolMessages...)
			}
		}
	}

}
