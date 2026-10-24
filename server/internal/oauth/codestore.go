package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// CodeStore stores single-use authorization codes in DynamoDB with a TTL.
type CodeStore struct {
	client    *dynamodb.Client
	tableName string
	nowUnix   func() int64 // injectable for tests
}

// NewCodeStore creates a CodeStore. Table name comes from OAUTH_CODES_TABLE
// (default "nutrits-oauth-codes").
func NewCodeStore(client *dynamodb.Client) *CodeStore {
	table := os.Getenv("OAUTH_CODES_TABLE")
	if table == "" {
		table = "nutrits-oauth-codes"
	}
	return &CodeStore{client: client, tableName: table, nowUnix: func() int64 { return time.Now().Unix() }}
}

// Put stores the code (keyed by its hash) with a TTL of authCodeTTL.
func (s *CodeStore) Put(ctx context.Context, codeHash string, code AuthCode) error {
	data, err := json.Marshal(code)
	if err != nil {
		return fmt.Errorf("encode auth code: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.tableName),
		Item: map[string]types.AttributeValue{
			"code_hash":  &types.AttributeValueMemberS{Value: codeHash},
			"data":       &types.AttributeValueMemberS{Value: string(data)},
			"expires_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(s.nowUnix()+int64(authCodeTTL.Seconds()), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("put auth code: %w", err)
	}
	return nil
}

// Take atomically deletes and returns the code (single-use). The second return
// is false if the code is absent or already expired.
func (s *CodeStore) Take(ctx context.Context, codeHash string) (AuthCode, bool, error) {
	out, err := s.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:    aws.String(s.tableName),
		Key:          map[string]types.AttributeValue{"code_hash": &types.AttributeValueMemberS{Value: codeHash}},
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return AuthCode{}, false, fmt.Errorf("take auth code: %w", err)
	}
	raw, ok := out.Attributes["data"].(*types.AttributeValueMemberS)
	if !ok {
		return AuthCode{}, false, nil
	}
	exp, ok := out.Attributes["expires_at"].(*types.AttributeValueMemberN)
	if !ok || codeExpired(exp.Value) {
		return AuthCode{}, false, nil
	}
	var decoded AuthCode
	if err := json.Unmarshal([]byte(raw.Value), &decoded); err != nil {
		return AuthCode{}, false, fmt.Errorf("decode auth code: %w", err)
	}
	return decoded, true, nil
}

// codeExpired reports whether a unix-seconds ttl string is in the past. A missing
// or unparseable value fails CLOSED (treated as expired) because DynamoDB TTL
// deletion is best-effort and this check is the authoritative expiry guard.
func codeExpired(ttl string) bool {
	unix, err := strconv.ParseInt(ttl, 10, 64)
	if err != nil {
		return true
	}
	return time.Now().Unix() > unix
}
