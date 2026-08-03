package webauthn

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

const sessionTTL = 5 * time.Minute

// DynamoStore is a DynamoDB-backed SessionStore with TTL.
type DynamoStore struct {
	client    *dynamodb.Client
	tableName string
}

// NewDynamoStore creates a DynamoStore. Table name comes from
// WEBAUTHN_SESSIONS_TABLE (default "nutrits-webauthn-sessions").
func NewDynamoStore(client *dynamodb.Client) *DynamoStore {
	table := os.Getenv("WEBAUTHN_SESSIONS_TABLE")
	if table == "" {
		table = "nutrits-webauthn-sessions"
	}
	return &DynamoStore{client: client, tableName: table}
}

// Put stores the session with a TTL.
func (s *DynamoStore) Put(ctx context.Context, id string, sess Session) error {
	data, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.tableName),
		Item: map[string]types.AttributeValue{
			"session_id": &types.AttributeValueMemberS{Value: id},
			"data":       &types.AttributeValueMemberS{Value: string(data)},
			"expires_at": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("put session: %w", err)
	}
	return nil
}

// Take loads and deletes the session (single-use).
func (s *DynamoStore) Take(ctx context.Context, id string) (Session, bool, error) {
	out, err := s.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:    aws.String(s.tableName),
		Key:          map[string]types.AttributeValue{"session_id": &types.AttributeValueMemberS{Value: id}},
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return Session{}, false, fmt.Errorf("take session: %w", err)
	}
	raw, ok := out.Attributes["data"].(*types.AttributeValueMemberS)
	if !ok {
		return Session{}, false, nil
	}
	// TTL deletion is not instantaneous; treat an expired-but-present row as absent.
	if exp, ok := out.Attributes["expires_at"].(*types.AttributeValueMemberN); ok {
		if unix, perr := strconv.ParseInt(exp.Value, 10, 64); perr == nil && time.Now().Unix() > unix {
			return Session{}, false, nil
		}
	}
	var decoded Session
	if err := json.Unmarshal([]byte(raw.Value), &decoded); err != nil {
		return Session{}, false, fmt.Errorf("decode session: %w", err)
	}
	return decoded, true, nil
}
