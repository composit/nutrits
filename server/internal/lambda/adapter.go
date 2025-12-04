// Package lambda provides an adapter to run standard http.Handler as AWS Lambda functions.
package lambda

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/aws/aws-lambda-go/events"
)

// Adapter wraps an http.Handler to handle Lambda API Gateway requests.
type Adapter struct {
	handler http.Handler
}

// NewAdapter creates a new Lambda adapter for the given http.Handler.
func NewAdapter(handler http.Handler) *Adapter {
	return &Adapter{handler: handler}
}

// Handle processes an API Gateway request by converting it to an http.Request,
// passing it to the handler, and converting the response back.
func (a *Adapter) Handle(ctx context.Context, event events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	req, err := NewRequest(ctx, event)
	if err != nil {
		return events.APIGatewayProxyResponse{
			StatusCode: http.StatusInternalServerError,
			Body:       `{"error": "Failed to parse request"}`,
		}, nil
	}

	recorder := NewResponseRecorder()
	a.handler.ServeHTTP(recorder, req)

	return recorder.ToAPIGatewayResponse(), nil
}

// NewRequest converts an API Gateway request to a standard http.Request.
func NewRequest(ctx context.Context, event events.APIGatewayProxyRequest) (*http.Request, error) {
	// Build URL with query parameters
	u := &url.URL{
		Path:     event.Path,
		RawQuery: buildQueryString(event.QueryStringParameters, event.MultiValueQueryStringParameters),
	}

	// Create request body
	var body io.Reader
	if event.Body != "" {
		body = strings.NewReader(event.Body)
	}

	// Create the request
	req, err := http.NewRequestWithContext(ctx, event.HTTPMethod, u.String(), body)
	if err != nil {
		return nil, err
	}

	// Copy headers (prefer multi-value if available)
	if len(event.MultiValueHeaders) > 0 {
		for key, values := range event.MultiValueHeaders {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	} else {
		for key, value := range event.Headers {
			req.Header.Set(key, value)
		}
	}

	// Store path parameters in context for handlers that need them
	if len(event.PathParameters) > 0 {
		ctx = context.WithValue(req.Context(), pathParamsKey, event.PathParameters)
		req = req.WithContext(ctx)
	}

	return req, nil
}

// buildQueryString builds a query string from query parameters.
func buildQueryString(single map[string]string, multi map[string][]string) string {
	values := url.Values{}

	// Prefer multi-value if available
	if len(multi) > 0 {
		for key, vals := range multi {
			for _, v := range vals {
				values.Add(key, v)
			}
		}
	} else {
		for key, value := range single {
			values.Set(key, value)
		}
	}

	return values.Encode()
}

// Context key for path parameters
type contextKeyType string

const pathParamsKey contextKeyType = "pathParams"

// PathParam retrieves a path parameter from the request context.
func PathParam(r *http.Request, name string) string {
	params, ok := r.Context().Value(pathParamsKey).(map[string]string)
	if !ok {
		return ""
	}
	return params[name]
}

// ResponseRecorder captures HTTP response data for conversion to API Gateway format.
type ResponseRecorder struct {
	StatusCode int
	Headers    http.Header
	Body       *bytes.Buffer
}

// NewResponseRecorder creates a new ResponseRecorder.
func NewResponseRecorder() *ResponseRecorder {
	return &ResponseRecorder{
		StatusCode: http.StatusOK,
		Headers:    make(http.Header),
		Body:       new(bytes.Buffer),
	}
}

// Header returns the response headers.
func (r *ResponseRecorder) Header() http.Header {
	return r.Headers
}

// Write writes data to the response body.
func (r *ResponseRecorder) Write(data []byte) (int, error) {
	return r.Body.Write(data)
}

// WriteHeader sets the status code.
func (r *ResponseRecorder) WriteHeader(statusCode int) {
	r.StatusCode = statusCode
}

// ToAPIGatewayResponse converts the recorded response to an API Gateway response.
func (r *ResponseRecorder) ToAPIGatewayResponse() events.APIGatewayProxyResponse {
	// Convert headers to single-value map (API Gateway v1 format)
	headers := make(map[string]string)
	for key, values := range r.Headers {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}

	return events.APIGatewayProxyResponse{
		StatusCode: r.StatusCode,
		Headers:    headers,
		Body:       r.Body.String(),
	}
}
