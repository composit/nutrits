package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
)

// CloudWatch Logs event structure
type CloudWatchLogsData struct {
	MessageType         string              `json:"messageType"`
	Owner               string              `json:"owner"`
	LogGroup            string              `json:"logGroup"`
	LogStream           string              `json:"logStream"`
	SubscriptionFilters []string            `json:"subscriptionFilters"`
	LogEvents           []CloudWatchLogEvent `json:"logEvents"`
}

type CloudWatchLogEvent struct {
	ID        string `json:"id"`
	Timestamp int64  `json:"timestamp"`
	Message   string `json:"message"`
}

// Loki structures
type LokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]string        `json:"values"`
}

type LokiPayload struct {
	Streams []LokiStream `json:"streams"`
}

type LambdaResponse struct {
	StatusCode int               `json:"statusCode"`
	Body       string            `json:"body"`
	Headers    map[string]string `json:"headers,omitempty"`
}

var (
	lokiURL      = os.Getenv("LOKI_URL")
	lokiUsername = os.Getenv("LOKI_USERNAME")
	lokiAPIKey   = os.Getenv("LOKI_API_KEY")
	environment  = os.Getenv("ENVIRONMENT")
)

func handler(ctx context.Context, event events.CloudwatchLogsEvent) (LambdaResponse, error) {
	// Decode base64 data
	compressedData, err := base64.StdEncoding.DecodeString(event.AWSLogs.Data)
	if err != nil {
		return errorResponse(fmt.Sprintf("Failed to decode base64 data: %v", err)), err
	}

	// Decompress gzip data
	reader, err := gzip.NewReader(bytes.NewReader(compressedData))
	if err != nil {
		return errorResponse(fmt.Sprintf("Failed to create gzip reader: %v", err)), err
	}
	defer reader.Close()

	uncompressedData, err := io.ReadAll(reader)
	if err != nil {
		return errorResponse(fmt.Sprintf("Failed to decompress data: %v", err)), err
	}

	// Parse CloudWatch Logs data
	var logData CloudWatchLogsData
	if err := json.Unmarshal(uncompressedData, &logData); err != nil {
		return errorResponse(fmt.Sprintf("Failed to parse log data: %v", err)), err
	}

	// Build Loki streams
	streams := make([]LokiStream, 0, len(logData.LogEvents))
	for _, logEvent := range logData.LogEvents {
		// Convert timestamp from milliseconds to nanoseconds
		timestampNs := strconv.FormatInt(logEvent.Timestamp*1000000, 10)

		stream := LokiStream{
			Stream: map[string]string{
				"log_group":   logData.LogGroup,
				"log_stream":  logData.LogStream,
				"job":         "cloudwatch",
				"environment": environment,
			},
			Values: [][]string{
				{timestampNs, logEvent.Message},
			},
		}
		streams = append(streams, stream)
	}

	// Create Loki payload
	lokiPayload := LokiPayload{
		Streams: streams,
	}

	payloadBytes, err := json.Marshal(lokiPayload)
	if err != nil {
		return errorResponse(fmt.Sprintf("Failed to marshal Loki payload: %v", err)), err
	}

	// Send to Loki
	if err := sendToLoki(payloadBytes); err != nil {
		return errorResponse(fmt.Sprintf("Error forwarding to Loki: %v", err)), err
	}

	fmt.Printf("Successfully forwarded %d log events to Loki\n", len(logData.LogEvents))

	return LambdaResponse{
		StatusCode: 200,
		Body:       `{"message": "Success"}`,
	}, nil
}

func sendToLoki(payload []byte) error {
	// Create HTTP request
	req, err := http.NewRequest("POST", lokiURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Add headers
	req.Header.Set("Content-Type", "application/json")

	// Create basic auth header
	auth := lokiUsername + ":" + lokiAPIKey
	encodedAuth := base64.StdEncoding.EncodeToString([]byte(auth))
	req.Header.Set("Authorization", "Basic "+encodedAuth)

	// Send request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Loki returned status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

func errorResponse(message string) LambdaResponse {
	return LambdaResponse{
		StatusCode: 500,
		Body:       fmt.Sprintf(`{"error": "%s"}`, message),
	}
}

func main() {
	lambda.Start(handler)
}
