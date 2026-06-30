// Package ai — vision describe-meal call.
package ai

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	bedrocktypes "github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

const visionSystemPrompt = `You are a vision assistant that describes meals from photos for nutritional lookup.
If the image is primarily a barcode (e.g. a UPC/EAN product barcode), do not describe any food. Instead output exactly one line in the format:
- barcode: <digits>
where <digits> is the barcode number read from the image. If you cannot read the digits, use "unknown" in their place. Output nothing else.
Otherwise, list each visible food on its own line, in the format:
- <food name>, <preparation method>, ~<portion estimate with unit>
Prefer common food names that match the USDA Food Data Central database.
If the user provides text alongside the image, treat that text as ground truth for portions and ingredients.
Do not include nutritional values, opinions, or commentary. Output only the food list.`

// VisionAgent calls a vision-capable Bedrock model to describe a meal image.
type VisionAgent struct {
	client *bedrockruntime.Client

	// MockTransport, if non-nil, is used instead of the real Bedrock call.
	// The string passed combines system + user text. For tests and local dev.
	MockTransport func(prompt string) (string, error)
}

// NewVisionAgent constructs a VisionAgent. Pass nil for the client in mock/test mode.
func NewVisionAgent(client *bedrockruntime.Client) *VisionAgent {
	return &VisionAgent{client: client}
}

// DescribeMeal sends imageBytes + optional userText to the vision model and returns a description.
func (v *VisionAgent) DescribeMeal(ctx context.Context, logger *slog.Logger, imageBytes []byte, contentType, userText string) (string, error) {
	if v.MockTransport != nil {
		logger.Info("VisionAgent: using mock transport")
		return v.MockTransport("system: " + visionSystemPrompt + "\nuser: " + userText + "\n(ground truth)")
	}
	if mockURL := os.Getenv("BEDROCK_MOCK_URL"); mockURL != "" {
		return invokeMockHTTP(ctx, logger, mockURL, "DESCRIBE_MEAL_IMAGE: "+userText)
	}

	modelID := os.Getenv("BEDROCK_VISION_MODEL_ID")
	if modelID == "" {
		return "", fmt.Errorf("BEDROCK_VISION_MODEL_ID not set")
	}

	format, err := bedrockImageFormat(contentType)
	if err != nil {
		return "", err
	}

	userBlocks := []bedrocktypes.ContentBlock{
		&bedrocktypes.ContentBlockMemberImage{Value: bedrocktypes.ImageBlock{
			Format: format,
			Source: &bedrocktypes.ImageSourceMemberBytes{Value: imageBytes},
		}},
	}
	if userText != "" {
		userBlocks = append(userBlocks, &bedrocktypes.ContentBlockMemberText{Value: "Ground truth from user: " + userText})
	}

	out, err := v.client.Converse(ctx, &bedrockruntime.ConverseInput{
		ModelId: aws.String(modelID),
		System: []bedrocktypes.SystemContentBlock{
			&bedrocktypes.SystemContentBlockMemberText{Value: visionSystemPrompt},
		},
		Messages: []bedrocktypes.Message{
			{
				Role:    bedrocktypes.ConversationRoleUser,
				Content: userBlocks,
			},
		},
	})
	if err != nil {
		logger.Error("Converse call failed", "error", err, "model_id", modelID)
		return "", fmt.Errorf("bedrock converse: %w", err)
	}

	msg, ok := out.Output.(*bedrocktypes.ConverseOutputMemberMessage)
	if !ok || len(msg.Value.Content) == 0 {
		return "", fmt.Errorf("converse returned no message content")
	}

	textBlock, ok := msg.Value.Content[0].(*bedrocktypes.ContentBlockMemberText)
	if !ok {
		return "", fmt.Errorf("converse first content block is not text")
	}

	return textBlock.Value, nil
}

// bedrockImageFormat maps an HTTP content type to a Bedrock ImageFormat constant.
func bedrockImageFormat(contentType string) (bedrocktypes.ImageFormat, error) {
	switch contentType {
	case "image/jpeg", "image/jpg":
		return bedrocktypes.ImageFormatJpeg, nil
	case "image/png":
		return bedrocktypes.ImageFormatPng, nil
	case "image/webp":
		return bedrocktypes.ImageFormatWebp, nil
	default:
		return "", fmt.Errorf("unsupported image content type: %s", contentType)
	}
}
