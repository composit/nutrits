# Managing Secrets with Pass Password Manager

This project supports loading secrets from the `pass` password manager to avoid hardcoding sensitive values like API keys.

## Prerequisites

Install `pass` if you haven't already:
```bash
sudo apt install pass
```

## Quick Start

### Option 1: One-line command (Recommended)

Export the API key from pass directly when starting docker-compose:

```bash
REAL_USDA_API_KEY=$(pass show path/to/usda-api-key) docker compose up -d
```

Replace `path/to/usda-api-key` with the actual path in your pass store.

### Option 2: Use the helper script

Load secrets into `.env` file:
```bash
./scripts/load-secrets.sh
```

This will prompt you for the pass path and update the `.env` file.

### Option 3: Use the start script

Start the development environment with secrets:
```bash
./scripts/start-dev-with-secrets.sh
```

This will check for secrets and optionally load them from pass before starting containers.

## Manual Setup

1. **Store your USDA API key in pass:**
   ```bash
   pass insert nutrits/usda-api-key
   ```

2. **Add to `.env` file:**
   ```bash
   REAL_USDA_API_KEY=$(pass show nutrits/usda-api-key)
   ```

3. **Or export as environment variable:**
   ```bash
   export REAL_USDA_API_KEY=$(pass show nutrits/usda-api-key)
   docker compose up -d
   ```

## Environment Variables

The following secrets can be managed:

- `REAL_USDA_API_KEY` - USDA FoodData Central API key (for real nutrition data)
- `JWT_SECRET` - JWT signing secret (already set to dev value in docker-compose.yml)
- `DB_PASSWORD` - Database password (already set to dev value in docker-compose.yml)

## Security Notes

- The `.env` file is gitignored to prevent accidental commits
- Never commit secrets to version control
- Use different secrets for production environments
- The `.env.example` file shows which variables are needed without exposing values

## Docker Compose Integration

The `docker-compose.yml` file uses environment variable substitution:

```yaml
environment:
  REAL_USDA_API_KEY: ${REAL_USDA_API_KEY}
```

Docker Compose will:
1. First check for the variable in your shell environment
2. Then check the `.env` file in the same directory as docker-compose.yml
3. Use an empty string if not found

## Troubleshooting

**Key not loading:**
- Verify the pass path: `pass show path/to/your/key`
- Check `.env` file permissions: `ls -la .env`
- Restart containers after updating: `docker compose up -d`

**Container not seeing the variable:**
- Check container env: `docker exec nutrits-mock-usda env | grep USDA`
- Recreate container: `docker compose up -d --force-recreate mock-usda`

## Alternative: Shell Alias

Add to your `~/.bashrc` or `~/.zshrc`:

```bash
alias nutrits-dev='REAL_USDA_API_KEY=$(pass show nutrits/usda-api-key) docker compose up -d'
```

Then just run:
```bash
nutrits-dev
```
