# Infra changes for meal image input (sibling repo: ../infra)

These changes live in the sibling Terraform repo, not in nutrits. Tracked separately from this app PR.

## tf/modules/nutrits/main.tf

1. Add `aws_s3_bucket "meal_images"` named `${var.project}-${var.environment}-meal-images`.
2. Enforce server-side encryption (`aws_s3_bucket_server_side_encryption_configuration` with AES256).
3. Block all public access (`aws_s3_bucket_public_access_block`).
4. CORS configuration allowing `PUT` and `GET` from the SPA origin (mirror whatever the existing API CORS uses — variable likely already exists).
5. Lifecycle rule to abort incomplete multipart uploads after 1 day.
6. Extend the bedrock-processor Lambda IAM role to allow `s3:GetObject` on `arn:aws:s3:::${bucket}/*`. PutObject is NOT granted to the Lambda (uploads come direct from the browser via presigned URL).
7. Add Lambda env vars: `MEAL_IMAGES_BUCKET = aws_s3_bucket.meal_images.id` and `BEDROCK_VISION_MODEL_ID = var.bedrock_vision_model_id`.
8. Extend Lambda IAM policy to allow `bedrock:InvokeModel` on the vision model ARN (in addition to the existing inline-agent permission).
9. Add API Gateway resources + methods for:
   - `POST /uploads/meal-image`
   - `POST /describe-meal-image`
   - `GET /meals/{id}/image-url`
   Mirror the existing `POST /analyze-meal` configuration (auth, integration, CORS OPTIONS sibling).

## tf/nutrits/{prod,staging}/

Add `bedrock_vision_model_id` variable + value. Recommend `anthropic.claude-haiku-4-5-...` (confirm exact model id in Bedrock console).

## nutrits/dev/docker-compose.yml

Add `minio` service:
```yaml
minio:
  image: minio/minio:latest
  ports: ["9000:9000", "9001:9001"]
  environment:
    MINIO_ROOT_USER: minio
    MINIO_ROOT_PASSWORD: minio123
  command: server /data --console-address :9001
```

Add an init container or one-time `mc mb` step to create the `nutrits-dev-meal-images` bucket.

Update the local-server env to include:
- `MEAL_IMAGES_BUCKET=nutrits-dev-meal-images`
- `S3_ENDPOINT_URL=http://minio:9000`
- `AWS_ACCESS_KEY_ID=minio`
- `AWS_SECRET_ACCESS_KEY=minio123`
- `AWS_REGION=us-east-1`

## nutrits/dev/mock-ai-server.go

Add a handler for the describe path. The local VisionAgent in `BEDROCK_MOCK_URL` mode POSTs `{prompt: "DESCRIBE_MEAL_IMAGE: <user text>"}`; respond with `{response: "Grilled chicken (~6 oz), broccoli (~1 cup), brown rice (~1/2 cup)"}` or similar canned text.
