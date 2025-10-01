# Kubernetes Deployment Guide - File Importer Go

Complete guide to deploy the optimized Go file importer to Kubernetes.

## 🎯 Prerequisites

- Kubernetes cluster (local or cloud)
- `kubectl` configured and connected to your cluster
- Docker installed for building images
- Access to a container registry (Docker Hub, GitHub Container Registry, etc.)

## 📋 Deployment Steps

### Step 1: Build Docker Image

```bash
# Build the optimized image
docker build -t file-importer-go:v1.0.0 .

# Verify the build
docker images | grep file-importer-go
```

### Step 2: Tag and Push to Registry

**Option A: Docker Hub**
```bash
# Tag for Docker Hub
docker tag file-importer-go:v1.0.0 YOUR_DOCKERHUB_USERNAME/file-importer-go:v1.0.0

# Login to Docker Hub
docker login

# Push to registry
docker push YOUR_DOCKERHUB_USERNAME/file-importer-go:v1.0.0
```

**Option B: GitHub Container Registry**
```bash
# Tag for GitHub
docker tag file-importer-go:v1.0.0 ghcr.io/YOUR_GITHUB_USERNAME/file-importer-go:v1.0.0

# Login to GitHub Container Registry
echo $GITHUB_TOKEN | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin

# Push to registry
docker push ghcr.io/YOUR_GITHUB_USERNAME/file-importer-go:v1.0.0
```

**Option C: Local Kubernetes (minikube/kind)**
```bash
# For minikube - load image directly
minikube image load file-importer-go:v1.0.0

# For kind - load image directly
kind load docker-image file-importer-go:v1.0.0
```

### Step 3: Create Kubernetes Secrets

```bash
# Apply the secrets (already prepared in k8s/secrets.yaml)
kubectl apply -f k8s/secrets.yaml

# Verify secrets created
kubectl get secrets file-importer-secrets
```

### Step 4: Update Deployment Image Reference

Edit `k8s/deployment-production.yaml` and update the image line:

```yaml
# If using Docker Hub
image: YOUR_DOCKERHUB_USERNAME/file-importer-go:v1.0.0

# If using GitHub Container Registry
image: ghcr.io/YOUR_GITHUB_USERNAME/file-importer-go:v1.0.0

# If using local (minikube/kind)
image: file-importer-go:v1.0.0
imagePullPolicy: Never  # Important for local images
```

### Step 5: Deploy to Kubernetes

```bash
# Apply the deployment
kubectl apply -f k8s/deployment-production.yaml

# Verify deployment
kubectl get deployments
kubectl get pods
```

### Step 6: Verify Deployment

```bash
# Check pod status
kubectl get pods -l app=file-importer-go

# View logs
kubectl logs -f deployment/file-importer-go

# Check health endpoint
kubectl port-forward deployment/file-importer-go 8080:8080
# Then visit http://localhost:8080/health
```

## 🔍 Monitoring and Troubleshooting

### Check Pod Status
```bash
# Get detailed pod information
kubectl describe pod -l app=file-importer-go

# View recent events
kubectl get events --sort-by='.lastTimestamp'
```

### View Logs
```bash
# Follow logs in real-time
kubectl logs -f deployment/file-importer-go

# View last 100 lines
kubectl logs deployment/file-importer-go --tail=100

# View logs from previous pod (if crashed)
kubectl logs deployment/file-importer-go --previous
```

### Access Pod Shell
```bash
# Execute shell in running pod
kubectl exec -it deployment/file-importer-go -- /bin/sh

# Check files in pod
kubectl exec deployment/file-importer-go -- ls -la /app
```

### Check Resource Usage
```bash
# View resource consumption
kubectl top pod -l app=file-importer-go

# View resource limits
kubectl describe pod -l app=file-importer-go | grep -A 5 "Limits:"
```

## 🎯 Configuration

### Environment Variables

All configuration is managed through Kubernetes secrets and environment variables:

- **Database**: `DATABASE_URL` (from secret)
- **SFTP**: `AWS_HOST`, `AWS_USER`, `AWS_KEY_PATH` (from secret)
- **S3**: `S3_ENDPOINT`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` (from secret)
- **Processing**: `PROCESSING_INTERVAL_MINUTES=5`, `MAX_CONCURRENT_FILES=5`

### Scaling

```bash
# Scale to multiple replicas (if needed)
kubectl scale deployment file-importer-go --replicas=2

# Enable autoscaling
kubectl autoscale deployment file-importer-go --min=1 --max=3 --cpu-percent=80
```

## 🚀 Updates and Rollbacks

### Rolling Update
```bash
# Update to new version
kubectl set image deployment/file-importer-go file-importer=file-importer-go:v1.1.0

# Check rollout status
kubectl rollout status deployment/file-importer-go
```

### Rollback
```bash
# Rollback to previous version
kubectl rollout undo deployment/file-importer-go

# Rollback to specific revision
kubectl rollout undo deployment/file-importer-go --to-revision=2

# View rollout history
kubectl rollout history deployment/file-importer-go
```

## 🔒 Security Best Practices

1. **Secrets Management**: All sensitive data in Kubernetes secrets
2. **Non-root User**: Container runs as non-root (UID 1001)
3. **Resource Limits**: CPU and memory limits prevent resource exhaustion
4. **Read-only Filesystem**: SFTP key mounted read-only
5. **Network Policies**: Consider adding network policies for production

## 📊 Performance Tuning

### For Large Files (Monthly Processing)
```yaml
resources:
  requests:
    memory: "1Gi"
    cpu: "1000m"
  limits:
    memory: "4Gi"
    cpu: "4000m"
```

### For Regular Files (Daily Processing)
```yaml
resources:
  requests:
    memory: "512Mi"
    cpu: "500m"
  limits:
    memory: "2Gi"
    cpu: "2000m"
```

## ✅ Verification Checklist

- [ ] Docker image built successfully
- [ ] Image pushed to registry (or loaded locally)
- [ ] Kubernetes secrets created
- [ ] Deployment applied
- [ ] Pod is running
- [ ] Health check passing
- [ ] Logs show successful initialization
- [ ] SFTP connection working
- [ ] Database connection working
- [ ] S3 connection working
- [ ] Files being processed

## 🎉 Success Indicators

Your deployment is successful when you see:
- ✅ Pod status: `Running`
- ✅ Ready: `1/1`
- ✅ Logs show: "✅ File importer initialized successfully"
- ✅ Health endpoint returns: `200 OK`
- ✅ Files are being processed from SFTP

## 📞 Support

If you encounter issues:
1. Check pod logs: `kubectl logs -f deployment/file-importer-go`
2. Check pod events: `kubectl describe pod -l app=file-importer-go`
3. Verify secrets: `kubectl get secrets file-importer-secrets`
4. Check resource usage: `kubectl top pod -l app=file-importer-go`
