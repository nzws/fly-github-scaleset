# Fly.io GitHub Actions Runner Scale Set

GitHub Actions self-hosted runners that auto-scale on Fly.io.

## Setup

### 1. Create a GitHub App

Read this: [Authenticating ARC to the GitHub API](https://docs.github.com/en/actions/tutorials/use-actions-runner-controller/authenticate-to-the-api)

### 2. Deploy controller

```bash
fly launch --no-deploy --org <your-fly-org>
fly secrets set GITHUB_APP_CLIENT_ID="Iv1.xxx"
fly secrets set GITHUB_APP_INSTALLATION_ID="12345"
fly secrets set GITHUB_APP_PRIVATE_KEY="$(cat private-key.pem)"
fly secrets set GITHUB_CONFIG_URL="https://github.com/your-github-org"
fly secrets set FLY_ORG_SLUG="your-fly-org"
fly secrets set FLY_ORG_API_TOKEN="$(fly tokens create org --org <your-fly-org> --name fly-scaleset)"
fly deploy --ha=false
```

### 4. Use in workflows

### Custom VM sizes

```yaml
jobs:
  build:
    runs-on:
      - fly-runner
      - fly-vm-size=performance-4x
    steps:
      - run: echo "Running on a bigger machine"
```

## Development

### Local testing

```bash
# Copy example config
cp .env.example .env

# Edit .env with your credentials
vim .env

# Run controller
go run ./cmd/controller
```

### Running tests

```bash
go test ./...
```
