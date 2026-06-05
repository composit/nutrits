# Nutrition MCP Rollout — Operator Runbook

This runbook covers the work that happens **outside the `nutrits` server repo** to deploy the new `nutrition-mcp` Lambda described in [the design spec](../specs/2026-06-04-multi-provider-nutrition-mcp-design.md). The server-side code changes were already implemented per [the implementation plan](../plans/2026-06-04-multi-provider-nutrition-mcp.md).

## Phase A — One-time per FatSecret app

1. Sign in to https://platform.fatsecret.com → your app → "Manage API → IP Restrictions".
2. Add the NAT Gateway EIP for **shared** (from `tf/shared`; one EIP serves both staging and prod). Find it with:

   ```bash
   cd ../infra
   terraform -chdir=tf/shared output nat_gateway_eip
   ```

3. Save. FatSecret may take up to 24 hours to propagate.
4. Confirm propagation: from a dev shell on the bastion, hit the FS OAuth endpoint. Success = `200` with an `access_token`; failure = `code 21 "Invalid IP address detected"`.

## Phase B — Seed FatSecret credentials in pass

```bash
pass insert nutrits/fatsecret/client_id        # paste id
pass insert nutrits/fatsecret/client_secret    # paste secret
```

## Phase C — Infra repo additions

In the sibling `../infra` repo, edit `tf/modules/nutrits/main.tf` to add:

1. **Secrets Manager secret** for FS credentials (separate from existing app secret):

   ```hcl
   resource "aws_secretsmanager_secret" "fatsecret" {
     name = "nutrits/${var.environment}/fatsecret"
   }
   resource "aws_secretsmanager_secret_version" "fatsecret" {
     secret_id     = aws_secretsmanager_secret.fatsecret.id
     secret_string = jsonencode({
       client_id     = var.fatsecret_client_id
       client_secret = var.fatsecret_client_secret
     })
   }
   ```

2. **DynamoDB cache table:**

   ```hcl
   resource "aws_dynamodb_table" "nutrition_cache" {
     name         = "nutrits-${var.environment}-nutrition-cache"
     billing_mode = "PAY_PER_REQUEST"
     hash_key     = "cache_key"
     attribute {
       name = "cache_key"
       type = "S"
     }
     ttl {
       attribute_name = "ttl"
       enabled        = true
     }
   }
   ```

3. **New Lambda function** (mirrors `aws_lambda_function.usda_mcp` config: same VPC subnets, same SGs, same runtime, same IAM role pattern):

   ```hcl
   resource "aws_lambda_function" "nutrition_mcp" {
     function_name = "nutrits-${var.environment}-nutrition-mcp"
     s3_bucket     = data.aws_s3_bucket.artifacts.bucket
     s3_key        = "nutrition-mcp/${var.version}/nutrition-mcp-function.zip"
     handler       = "bootstrap"
     runtime       = "provided.al2"
     architectures = ["x86_64"]
     role          = aws_iam_role.nutrition_mcp.arn
     timeout       = 10
     memory_size   = 256
     vpc_config {
       subnet_ids         = data.aws_subnets.private.ids
       security_group_ids = [aws_security_group.lambda_egress.id]
     }
     environment {
       variables = {
         USDA_API_KEY          = var.usda_api_key
         FS_SECRET_ARN         = aws_secretsmanager_secret.fatsecret.arn
         NUTRITION_CACHE_TABLE = aws_dynamodb_table.nutrition_cache.name
       }
     }
   }
   ```

4. **IAM role + policy** for the new Lambda — copy the `usda_mcp` role and add `secretsmanager:GetSecretValue` on `aws_secretsmanager_secret.fatsecret.arn`, plus `dynamodb:GetItem` and `dynamodb:PutItem` on `aws_dynamodb_table.nutrition_cache.arn`. Keep VPC permissions identical.

5. Add new TF variables to `tf/nutrits/{staging,prod}/main.tf`:

   ```hcl
   variable "fatsecret_client_id"     { type = string, sensitive = true }
   variable "fatsecret_client_secret" { type = string, sensitive = true }
   ```

6. Surface them at apply time from `pass` per existing convention. In `justfile`:

   ```bash
   export TF_VAR_fatsecret_client_id="$(pass show nutrits/fatsecret/client_id)"
   export TF_VAR_fatsecret_client_secret="$(pass show nutrits/fatsecret/client_secret)"
   ```

## Phase D — Apply staging

```bash
cd ../infra
just deploy-nutrits staging
```

Verify in the AWS console:
- `nutrits-staging-nutrition-mcp` Lambda exists, has the cache + secret env vars set, attached to private subnets.
- `nutrits-staging-nutrition-cache` DynamoDB table exists with TTL enabled.

## Phase E — First deploy of server code

Push the `nutrition-providers` branch (or merge to `staging` per project convention). CI builds and uploads `nutrition-mcp-function.zip`; the deploy step will detect the new Lambda and update its code.

## Phase F — Cut over staging Bedrock to nutrition-mcp

On `nutrits-staging-bedrock-processor`, set the env var:

```
MCP_LAMBDA_ARN = arn:aws:lambda:us-east-1:<acct>:function:nutrits-staging-nutrition-mcp
```

(Drop into the existing TF module's `environment.variables` block on the main Lambda.) Run `just deploy-nutrits staging`. The next `analyze-meal` call will use the new MCP.

## Phase G — Staging smoke test

From any dev shell with `aws lambda invoke`:

```bash
aws lambda invoke --function-name nutrits-staging-bedrock-processor \
  --payload "$(jq -nc '{httpMethod:"POST",path:"/analyze-meal",headers:{Authorization:"Bearer <token>"},body:"{\"description\":\"1 cup brown rice\"}"}')" \
  /tmp/out.json
```

Pass criteria for each probe:
- "1 cup brown rice" (generic) → response references ~124 kcal/100g and "Rice, brown".
- "Cheerios" (branded) → response references General Mills / Cheerios.
- A known Nutella UPC (`3017620422003`) → response references Nutella ~539 kcal/100g.

Rollback if any probe fails: set `MCP_LAMBDA_ARN` back to the USDA Lambda ARN and re-apply.

## Phase H — Soak ~1 week, then cut over prod

Watch Loki for:
- Any `ERROR`-level log with message containing `IP not allowlisted` (Phase A regression).
- Any `degraded: true` rate > a few percent of requests (router is exhausting providers; investigate before cutting over prod).

After ~1 week of clean logs, repeat Phases D–G against prod.

## Phase I — Decommission

Final PR removes:
- `server/cmd/usda-mcp/` (this repo)
- The corresponding `aws_lambda_function.usda_mcp` resource + IAM role in `../infra`
- The two `usda-mcp/...` lines in `.build.yml`

## Pre-cutover checklist (must be true before Phase F)

- [ ] NAT EIP allowlisted in FatSecret developer console
- [ ] `pass` contains `nutrits/fatsecret/client_id` and `client_secret`
- [ ] `nutrits-staging-nutrition-mcp` Lambda deployed with all env vars set
- [ ] `nutrits-staging-nutrition-cache` DynamoDB table exists
- [ ] Staging smoke-test script returns sensible nutrition for all three probe queries
