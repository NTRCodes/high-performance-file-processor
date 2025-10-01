# Kubernetes Deployment - File Importer Go

Production-ready Kubernetes deployment for the optimized Go file importer.

## 🎯 Overview

This directory contains all Kubernetes manifests and deployment scripts for running the file importer in a Kubernetes cluster.

## 📁 Files

- **`deployment-production.yaml`** - Main deployment manifest with service
- **`secrets.yaml`** - Kubernetes secrets template (base64 encoded)
- **`DEPLOYMENT_GUIDE.md`** - Comprehensive deployment guide
- **`README.md`** - This file

## 🚀 Quick Start

### Prerequisites

1. **Kubernetes cluster** (one of):
   - Local: minikube, kind, Docker Desktop
   - Cloud: GKE, EKS, AKS, DigitalOcean Kubernetes
   
2. **Tools installed**:
   - `docker` - For building images
   - `kubectl` - For deploying to Kubernetes
   - `git` - For cloning repository

3. **Credentials ready**:
   - Database connection string
   - SFTP credentials and private key
   - S3/DigitalOcean Spaces credentials
   - Metrics API key

### One-Command Deployment

```bash
# From the project root directory
chmod +x deploy-to-k8s.sh
./deploy-to-k8s.sh
```

The script will:
1. ✅ Build Docker image
2. ✅ Push to registry (or load locally)
3. ✅ Create Kubernetes secrets
4. ✅ Deploy to cluster
5. ✅ Wait for pods to be ready
6. ✅ Verify deployment

## 📋 Manual Deployment

If you prefer manual deployment:

### Step 1: Build Image

```bash
docker build -t file-importer-go:v1.0.0 .
```

### Step 2: Push to Registry

**For Docker Hub:**
```bash
docker tag file-importer-go:v1.0.0 YOUR_USERNAME/file-importer-go:v1.0.0
docker push YOUR_USERNAME/file-importer-go:v1.0.0
```

**For local Kubernetes:**
```bash
# minikube
minikube image load file-importer-go:v1.0.0

# kind
kind load docker-image file-importer-go:v1.0.0
```

### Step 3: Create Secrets

```bash
# Edit k8s/secrets.yaml with your credentials
# Then apply:
kubectl apply -f k8s/secrets.yaml
```

### Step 4: Deploy

```bash
# Update image name in deployment-production.yaml if needed
# Then apply:
kubectl apply -f k8s/deployment-production.yaml
```

### Step 5: Verify

```bash
kubectl get pods -l app=file-importer-go
kubectl logs -f deployment/file-importer-go
```

## 🔐 Secrets Configuration

The deployment requires the following secrets in `k8s/secrets.yaml`:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: file-importer-secrets
type: Opaque
data:
  database-url: <base64-encoded-postgres-url>
  sftp-host: <base64-encoded-sftp-host>
  sftp-user: <base64-encoded-sftp-username>
  sftp-private-key: <base64-encoded-private-key>
  s3-endpoint: <base64-encoded-s3-endpoint>
  s3-access-key-id: <base64-encoded-access-key>
  s3-secret-access-key: <base64-encoded-secret-key>
  metrics-api-key: <base64-encoded-api-key>
```

### Encoding Secrets

```bash
# Encode a value to base64
echo -n "your-secret-value" | base64

# Decode to verify
echo "encoded-value" | base64 -d
```

## 📊 Resource Configuration

### Default Resources

```yaml
resources:
  requests:
    memory: "512Mi"
    cpu: "500m"
  limits:
    memory: "2Gi"
    cpu: "2000m"
```

### For Large File Processing

If processing many large files (>200MB), increase resources:

```yaml
resources:
  requests:
    memory: "1Gi"
    cpu: "1000m"
  limits:
    memory: "4Gi"
    cpu: "4000m"
```

## 🔍 Monitoring

### View Logs

```bash
# Follow logs in real-time
kubectl logs -f deployment/file-importer-go

# View last 100 lines
kubectl logs deployment/file-importer-go --tail=100

# View logs from all pods
kubectl logs -l app=file-importer-go --all-containers=true
```

### Check Health

```bash
# Port forward to access health endpoint
kubectl port-forward deployment/file-importer-go 8080:8080

# In another terminal
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

### Resource Usage

```bash
# View current resource usage
kubectl top pod -l app=file-importer-go

# Describe pod for detailed info
kubectl describe pod -l app=file-importer-go
```

## 🔄 Updates and Rollbacks

### Update to New Version

```bash
# Build new version
docker build -t file-importer-go:v1.1.0 .
docker push YOUR_REGISTRY/file-importer-go:v1.1.0

# Update deployment
kubectl set image deployment/file-importer-go \
  file-importer=YOUR_REGISTRY/file-importer-go:v1.1.0

# Watch rollout
kubectl rollout status deployment/file-importer-go
```

### Rollback

```bash
# Rollback to previous version
kubectl rollout undo deployment/file-importer-go

# View rollout history
kubectl rollout history deployment/file-importer-go
```

## 🐛 Troubleshooting

### Pod Not Starting

```bash
# Check pod status
kubectl get pods -l app=file-importer-go

# View events
kubectl describe pod -l app=file-importer-go

# Check logs
kubectl logs -l app=file-importer-go
```

### Common Issues

**ImagePullBackOff:**
- Check image name is correct
- Verify image exists in registry
- Check imagePullPolicy setting

**CrashLoopBackOff:**
- Check logs: `kubectl logs -l app=file-importer-go`
- Verify secrets are created correctly
- Check resource limits

**Secrets Not Found:**
```bash
# Verify secrets exist
kubectl get secrets file-importer-secrets

# Recreate if needed
kubectl delete secret file-importer-secrets
kubectl apply -f k8s/secrets.yaml
```

## 📈 Scaling

### Manual Scaling

```bash
# Scale to 2 replicas
kubectl scale deployment file-importer-go --replicas=2

# Scale back to 1
kubectl scale deployment file-importer-go --replicas=1
```

### Auto-scaling

```bash
# Enable horizontal pod autoscaler
kubectl autoscale deployment file-importer-go \
  --min=1 --max=3 --cpu-percent=80
```

**Note:** For file processing, typically 1 replica is sufficient to avoid duplicate processing.

## 🔒 Security

- ✅ Runs as non-root user (UID 1001)
- ✅ Secrets stored in Kubernetes secrets
- ✅ SFTP key mounted read-only
- ✅ Resource limits prevent resource exhaustion
- ✅ Health checks for automatic recovery

## 🎯 Performance

**Expected Performance:**
- **Small files** (<10MB): ~5-10 seconds per file
- **Medium files** (10-50MB): ~30-60 seconds per file
- **Large files** (>200MB): ~5-10 minutes per file
- **Concurrent processing**: 5 files in parallel
- **Processing interval**: Every 5 minutes

## 📞 Support

For detailed deployment instructions, see [DEPLOYMENT_GUIDE.md](./DEPLOYMENT_GUIDE.md)

## ✅ Deployment Checklist

- [ ] Kubernetes cluster accessible
- [ ] Docker image built
- [ ] Image pushed to registry (or loaded locally)
- [ ] Secrets configured in `k8s/secrets.yaml`
- [ ] Secrets applied to cluster
- [ ] Deployment manifest updated with correct image
- [ ] Deployment applied
- [ ] Pod is running
- [ ] Health checks passing
- [ ] Logs show successful initialization
- [ ] Files being processed from SFTP

## 🎉 Success!

Once deployed, your file importer will:
- ✅ Process files from SFTP every 5 minutes
- ✅ Handle large files with dynamic timeouts
- ✅ Upload processed files to S3
- ✅ Send metrics to API
- ✅ Automatically recover from failures
- ✅ Scale based on resource usage
