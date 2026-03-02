# Fly.io × GitHub Actions Runner Scale Set

## Project Overview

This project implements a GitHub Actions self-hosted runner auto-scaling system on Fly.io without Kubernetes. It integrates the GitHub Actions Runner Scale Set Client with Fly.io Machines API to provide ephemeral runner environments.

**Status**: Production Ready

## Architecture

### Core Components

1. **Controller** (`cmd/controller/main.go`)
   - Manages the Scale Set Client connection
   - Implements message loop (GetMessage/DeleteMessage)
   - Coordinates runner creation and cleanup
   - Runs as a long-running Fly.io app

2. **createRunnerForJob** (`cmd/controller/main.go`)
   - Processes JobAssigned messages
   - Parses RequestLabels for dynamic configuration
   - Creates runners asynchronously with semaphore control

3. **Fly.io Client** (`internal/fly/client.go`)
   - Wraps Fly.io Machines API
   - Creates isolated apps with custom private networks
   - Manages machine lifecycle

4. **Runner Tracker** (`internal/tracker/tracker.go`)
   - Tracks active runners
   - Implements semaphore for concurrency control
   - Provides idempotency via RunnerRequestID
   - Provides capacity reporting

5. **App Cleanup** (`internal/fly/cleanup.go`)
   - Periodic background task (every 5 minutes)
   - Deletes orphaned apps (apps with no machines)

6. **Label Parser** (`internal/scaleset/labels.go`)
   - Parses RequestLabels for image and VM size
   - Enforces image allowlist for security
   - Provides default values fallback

### Runner Lifecycle

```
Job Request → GetMessage → JobAssigned → Parse RequestLabels → Create App → Create Machine
                              ↓                                     ↓
                        (Dynamic VMサイズ・イメージ)          (Auto-destroy on job completion)
                                                                    ↓
                                                              Cleanup removes app
```

## Key Design Decisions

### 1. Low-Level API Architecture

**Current Implementation**:
- Uses `GetMessage`/`DeleteMessage` directly for message processing
- Processes `JobAssigned` messages to access `RequestLabels`
- Enables dynamic VM size and image selection per job

**Benefits**:
- Full access to job-specific labels
- Complete idempotency with RunnerRequestID
- Fine-grained control over message ACK timing

### 2. Complete Isolation

Each runner gets:
- Dedicated Fly.io App
- Custom private network (`<app-name>-net`)
- Isolated environment variables

This prevents lateral movement and ensures security.

### 3. Ephemeral Design

- **Machines**: Auto-destroy on job completion
- **Apps**: Cleaned up periodically (5-minute interval)
- **JIT Config**: One-time use authentication

### 4. Semaphore-Based Concurrency Control

```go
// Maximum concurrent runners controlled by semaphore
tracker.Acquire()  // Non-blocking
defer tracker.Release()
```

## Directory Structure

```
fly-github-scaleset/
├── cmd/controller/          # Controller entry point
│   └── main.go             # Main application + message loop + createRunnerForJob
├── internal/
│   ├── config/             # Configuration management
│   ├── fly/                # Fly.io API wrapper
│   │   ├── client.go       # App/Machine operations
│   │   └── cleanup.go      # Periodic cleanup
│   ├── scaleset/           # Scale Set utilities
│   │   └── labels.go       # Label parsing (allowlist)
│   └── tracker/            # Runner tracking + idempotency
├── scripts/
│   └── start.sh            # Runner startup script
├── Dockerfile.runner        # Runner image
├── PLAN.md                 # Detailed implementation plan
└── NEXT_STEPS.md           # Progress tracking
```

## Configuration

All configuration is via environment variables:

```bash
# Required
GITHUB_APP_CLIENT_ID         # GitHub App client ID
GITHUB_APP_INSTALLATION_ID   # GitHub App installation ID
GITHUB_APP_PRIVATE_KEY       # GitHub App private key (PEM format)
GITHUB_CONFIG_URL            # https://github.com/org or https://github.com/org/repo
RUNNER_SCALE_SET             # Scale Set name (e.g., "fly-runner")
FLY_ORG_SLUG                 # Fly.io organization slug
FLY_ORG_API_TOKEN            # Fly.io API token
MAX_CONCURRENT_RUNNERS       # Maximum concurrent runners (default: 10)

# Optional
DEFAULT_VM_SIZE              # Default VM size (default: "shared-cpu-1x")
APP_NAME_PREFIX              # App name prefix (default: "flyscale-runner-")
```

## Development Guidelines

### Code Style

- Use clear, descriptive variable names
- Add comments for non-obvious logic
- Follow Go conventions (gofmt, golangci-lint)
- Log important events with structured logging (slog)

### Error Handling

- **Always handle errors** - don't ignore them
- Log errors with context: `logger.Error("msg", slog.String("error", err.Error()))`
- For runner creation failures: don't panic, just log and continue
- Semaphore release: always use `defer tracker.Release()`

### Logging Levels

- `Info`: Normal operations (runner created, app deleted)
- `Warn`: Recoverable issues (max runners reached, cleanup skipped)
- `Error`: Failures (runner creation failed, API error)
- `Debug`: Detailed diagnostics (only for troubleshooting)

## Known Limitations

### 1. App Cleanup Race Condition

**Problem**: App creation → Machine creation has a small window where cleanup might delete the app.

**Mitigation**: Cleanup runs every 5 minutes (provides implicit grace period).

**Note**: Cannot check App.CreatedAt (field doesn't exist in flaps.App).

## Testing

### Manual Testing

1. Start the controller:
   ```bash
   go run ./cmd/controller
   ```

2. Trigger a GitHub Actions workflow:
   ```yaml
   # Simple usage
   runs-on: fly-runner

   # With custom VM size
   runs-on:
     - fly-runner
     - vm-size=performance-4x

   # With custom image and VM size
   runs-on:
     - fly-runner
     - vm-size=shared-cpu-2x
     - image=runner-nodejs
   ```

3. Check logs for runner creation and job execution

### What to Verify

- ✅ Scale Set is created/reused correctly
- ✅ Runners are created when jobs arrive
- ✅ Dynamic VM size and image selection works
- ✅ Idempotency prevents duplicate runners (RunnerRequestID)
- ✅ Machines auto-destroy after job completion
- ✅ Apps are cleaned up periodically
- ✅ Semaphore prevents exceeding max concurrent runners

## Deployment

### 1. Build Runner Image

```bash
docker build -t runner-standard:latest -f Dockerfile.runner .
fly auth docker
docker tag runner-standard:latest registry.fly.io/<org>/runner-standard:latest
docker push registry.fly.io/<org>/runner-standard:latest
```

### 2. Deploy Controller

```bash
fly launch
fly secrets set GITHUB_APP_CLIENT_ID="..."
fly secrets set GITHUB_APP_INSTALLATION_ID="..."
fly secrets set GITHUB_APP_PRIVATE_KEY="$(cat private-key.pem)"
fly secrets set GITHUB_CONFIG_URL="https://github.com/org"
fly secrets set RUNNER_SCALE_SET="fly-runner"
fly secrets set FLY_ORG_SLUG="your-org"
fly secrets set FLY_ORG_API_TOKEN="your-token"
fly deploy
```

## Common Issues

### 1. `nil pointer dereference` on startup

**Cause**: Existing Scale Set found but GetRunnerScaleSet returns nil.

**Fix**: Current implementation deletes existing Scale Set and recreates it.

### 2. Jobs stuck in "Waiting for a runner"

**Causes**:
- GitHub App not installed on repository
- Repository access not granted to GitHub App
- Scale Set labels don't match `runs-on` labels

**Fix**: Check GitHub App settings → Repository access.

### 3. Apps not being cleaned up

**Cause**: Cleanup process may have errors.

**Fix**: Check controller logs for cleanup errors. Manually delete with:
```bash
fly apps destroy <app-name>
```

## Future Enhancements

1. **Metrics and monitoring**
   - Export metrics to Prometheus
   - Dashboard for runner activity
   - Job success/failure rate tracking

2. **Multi-region support**
   - Create runners in different Fly.io regions
   - Region selection based on labels
   - Latency-based routing

3. **Advanced scheduling**
   - Priority-based job scheduling
   - Resource quotas per repository
   - Cost allocation tracking

4. **Health checks and diagnostics**
   - Runner health monitoring
   - Automatic problem detection
   - Self-healing capabilities

## Important Notes

### Security

- **JIT Config**: One-time use, automatically invalidated after job
- **Network Isolation**: Each runner has a private network
- **Image Allowlist**: Only approved images can be used (see `internal/scaleset/labels.go`)

### Cost Optimization

- **Idle state**: Zero runners, zero cost
- **Auto-destroy**: Machines deleted immediately after job
- **Cleanup**: Apps deleted within 5 minutes of becoming empty

### Maintenance

- Monitor controller logs regularly
- Check for orphaned apps occasionally
- Update runner image when new GitHub Actions Runner versions are released

## Support

For issues and questions:
- Check NEXT_STEPS.md for known issues
- Review PLAN.md for design rationale
- See examples in PLAN.md for implementation details
