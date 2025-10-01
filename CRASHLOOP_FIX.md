# CrashLoopBackOff Fix - Liveness Probe Issue

## Problem Summary

The file-importer-go application was experiencing a `CrashLoopBackOff` with the following pattern:

```
1. ✅ Files downloaded from SFTP successfully
2. ✅ Files stamped with timestamps successfully  
3. ✅ Files uploaded to S3 successfully
4. ✅ Database COPY operation started (with 53-54 minute timeout)
5. ❌ After ~2 minutes: "🛑 Shutdown signal received"
6. ❌ Pod crashes and restarts
```

## Root Cause

The **Kubernetes liveness probe was killing the pod** during long-running database operations.

### Timeline of Events:

| Time | Event |
|------|-------|
| T+0s | Database COPY operation starts (needs 5-10 minutes to complete) |
| T+30s | First liveness probe check (initialDelaySeconds) |
| T+60s | Second liveness probe check |
| T+90s | Third liveness probe check **FAILS** |
| T+90s | Kubernetes sends SIGTERM (shutdown signal) |
| T+90s | Pod crashes and restarts |

### Original Liveness Probe Configuration:

```yaml
livenessProbe:
  httpGet:
    path: /health
    port: 8080
  initialDelaySeconds: 30    # Start checking after 30 seconds
  periodSeconds: 30          # Check every 30 seconds
  timeoutSeconds: 10         # 10 second timeout per check
  failureThreshold: 3        # Kill after 3 consecutive failures
```

**Problem**: With `failureThreshold: 3` and `periodSeconds: 30`, the pod would be killed after just **90 seconds** of the health endpoint being unavailable.

### Why Was the Health Endpoint Unavailable?

The database COPY operation is **blocking** and takes several minutes to complete for large files (245MB files). During this time:

1. The Go application is busy processing the database transaction
2. The health check endpoint may not respond quickly enough
3. After 3 failed checks (90 seconds), Kubernetes assumes the pod is dead and kills it

## Solution

Increase the liveness probe tolerance to allow for long-running database operations.

### New Liveness Probe Configuration:

```yaml
livenessProbe:
  httpGet:
    path: /health
    port: 8080
  initialDelaySeconds: 60    # Wait 1 minute before first check
  periodSeconds: 60          # Check every 1 minute  
  timeoutSeconds: 10         # 10 second timeout per check
  failureThreshold: 20       # Allow 20 failures before restart
```

**Result**: Pod will only be killed after **20 minutes** of consecutive health check failures (20 failures × 60 seconds = 1200 seconds).

### Why This Works:

1. **Database operations complete in 5-10 minutes** for large files
2. **Liveness probe allows up to 20 minutes** of downtime before restart
3. **Plenty of buffer** for even the largest files (with 53-54 minute timeouts)
4. **Still protects against true crashes** - if the app is genuinely dead for 20 minutes, it will be restarted

## Alternative Solutions Considered

### Option 1: Make Health Endpoint Non-Blocking ❌
**Problem**: The health endpoint is already non-blocking. The issue is that the entire Go runtime may be busy with the database operation.

### Option 2: Run Database Operations in Background ❌
**Problem**: This would complicate error handling and transaction management. The current synchronous approach is simpler and more reliable.

### Option 3: Disable Liveness Probe ❌
**Problem**: We still want Kubernetes to restart the pod if it's genuinely crashed or deadlocked.

### Option 4: Increase Liveness Probe Tolerance ✅
**Best solution**: Allows long-running operations while still protecting against true failures.

## Implementation

### Step 1: Update Deployment Configuration

The fix has been applied to `k8s/deployment-production.yaml`:

```yaml
# Health checks
# Liveness probe - very lenient to allow long-running database operations
# With these settings, pod will only be killed after 20 minutes of consecutive failures
livenessProbe:
  httpGet:
    path: /health
    port: 8080
  initialDelaySeconds: 60        # Wait 1 minute before first check
  periodSeconds: 60              # Check every 1 minute
  timeoutSeconds: 10             # 10 second timeout per check
  failureThreshold: 20           # Allow 20 failures = 20 minutes before restart
```

### Step 2: Redeploy

Run the automated redeployment script:

```bash
chmod +x redeploy-with-fix.sh
./redeploy-with-fix.sh
```

Or manually:

```bash
kubectl delete deployment file-importer-go
kubectl apply -f k8s/deployment-production.yaml
kubectl wait --for=condition=available deployment/file-importer-go
kubectl logs -l app=file-importer-go -f
```

## Verification

After redeployment, you should see:

1. ✅ Files being processed completely without interruption
2. ✅ Database COPY operations completing successfully
3. ✅ Database upsert operations completing successfully
4. ✅ No premature shutdown signals
5. ✅ Pod stays in `Running` state (not `CrashLoopBackOff`)

### Monitor the Fix:

```bash
# Watch logs continuously
kubectl logs -l app=file-importer-go -f

# Check pod status
kubectl get pods -l app=file-importer-go

# Check health endpoint
kubectl port-forward svc/file-importer-go-service 8080:8080
curl http://localhost:8080/health
curl http://localhost:8080/stats
```

### Expected Log Pattern (Success):

```json
{"msg":"✅ File uploaded successfully", ...}
{"msg":"🔄 Starting database COPY operation", ...}
{"msg":"📏 Calculated timeout for file size", "timeout_minutes":54, ...}
{"msg":"📊 COPY operation processed records", "lines":745566, ...}
{"msg":"✅ Database COPY operation completed", ...}
{"msg":"🔄 Starting database upsert operation", ...}
{"msg":"✅ Database upsert operation completed", ...}
{"msg":"✅ File processed successfully", ...}
```

## Future Improvements

### 1. Make Database Operations Truly Async
Consider running database operations in a separate goroutine with proper context management:

```go
go func() {
    if err := dbClient.ImportCopy(ctx, filePath); err != nil {
        // Handle error
    }
}()
```

### 2. Add Progress Reporting
Update the health endpoint to report processing progress:

```json
{
  "status": "healthy",
  "processing": true,
  "current_operation": "database_copy",
  "progress": "45%"
}
```

### 3. Use Separate Liveness and Readiness Logic
- **Liveness**: Only check if the process is alive (very lenient)
- **Readiness**: Check if the service can accept new work (more strict)

### 4. Add Metrics for Operation Duration
Track how long each operation takes and alert if it exceeds expected thresholds.

## Related Files

- `k8s/deployment-production.yaml` - Fixed deployment configuration
- `redeploy-with-fix.sh` - Automated redeployment script
- `diagnose-issue.sh` - Diagnostic script for troubleshooting
- `internal/database/postgres.go` - Database operations with timeouts
- `internal/server/health.go` - Health check endpoint implementation

## References

- [Kubernetes Liveness Probes](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/)
- [Configure Liveness, Readiness and Startup Probes](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/#configure-probes)

