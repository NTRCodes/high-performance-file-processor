#!/bin/bash

set -e  # Exit on error

echo "🚀 Kubernetes Deployment Script - File Importer Go"
echo "=================================================="
echo ""

# Configuration
IMAGE_NAME="file-importer-go"
IMAGE_TAG="v1.0.0"
NAMESPACE="default"

# Color codes
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

# Function to print colored output
print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠️  $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

# Check prerequisites
echo "🔍 Checking prerequisites..."

if ! command -v docker &> /dev/null; then
    print_error "Docker is not installed"
    exit 1
fi
print_success "Docker found"

if ! command -v kubectl &> /dev/null; then
    print_error "kubectl is not installed"
    exit 1
fi
print_success "kubectl found"

# Check kubectl connection
if ! kubectl cluster-info &> /dev/null; then
    print_error "kubectl is not connected to a cluster"
    echo "Please configure kubectl to connect to your Kubernetes cluster"
    exit 1
fi
print_success "kubectl connected to cluster"

echo ""
echo "📦 Step 1: Building Docker Image"
echo "================================="

# Build Docker image
echo "Building ${IMAGE_NAME}:${IMAGE_TAG}..."
if docker build -t ${IMAGE_NAME}:${IMAGE_TAG} .; then
    print_success "Docker image built successfully"
else
    print_error "Docker build failed"
    exit 1
fi

echo ""
echo "🏷️  Step 2: Choose Deployment Target"
echo "===================================="
echo ""
echo "Select your deployment target:"
echo "  1) Local Kubernetes (minikube/kind/Docker Desktop)"
echo "  2) Docker Hub"
echo "  3) GitHub Container Registry"
echo "  4) Skip image push (already pushed)"
echo ""
read -p "Enter choice [1-4]: " choice

case $choice in
    1)
        echo ""
        echo "🔧 Detecting local Kubernetes..."
        
        # Check for minikube
        if command -v minikube &> /dev/null && minikube status &> /dev/null; then
            echo "Loading image into minikube..."
            minikube image load ${IMAGE_NAME}:${IMAGE_TAG}
            print_success "Image loaded into minikube"
            IMAGE_PULL_POLICY="Never"
        
        # Check for kind
        elif command -v kind &> /dev/null; then
            echo "Loading image into kind..."
            kind load docker-image ${IMAGE_NAME}:${IMAGE_TAG}
            print_success "Image loaded into kind"
            IMAGE_PULL_POLICY="Never"
        
        # Docker Desktop
        else
            print_warning "Using Docker Desktop - image already available"
            IMAGE_PULL_POLICY="IfNotPresent"
        fi
        
        FULL_IMAGE_NAME="${IMAGE_NAME}:${IMAGE_TAG}"
        ;;
    
    2)
        echo ""
        read -p "Enter Docker Hub username: " DOCKER_USERNAME
        
        FULL_IMAGE_NAME="${DOCKER_USERNAME}/${IMAGE_NAME}:${IMAGE_TAG}"
        
        echo "Tagging image..."
        docker tag ${IMAGE_NAME}:${IMAGE_TAG} ${FULL_IMAGE_NAME}
        
        echo "Pushing to Docker Hub..."
        if docker push ${FULL_IMAGE_NAME}; then
            print_success "Image pushed to Docker Hub"
        else
            print_error "Failed to push image. Did you run 'docker login'?"
            exit 1
        fi
        
        IMAGE_PULL_POLICY="Always"
        ;;
    
    3)
        echo ""
        read -p "Enter GitHub username: " GITHUB_USERNAME
        
        FULL_IMAGE_NAME="ghcr.io/${GITHUB_USERNAME}/${IMAGE_NAME}:${IMAGE_TAG}"
        
        echo "Tagging image..."
        docker tag ${IMAGE_NAME}:${IMAGE_TAG} ${FULL_IMAGE_NAME}
        
        echo "Pushing to GitHub Container Registry..."
        if docker push ${FULL_IMAGE_NAME}; then
            print_success "Image pushed to GitHub Container Registry"
        else
            print_error "Failed to push image. Did you run 'docker login ghcr.io'?"
            exit 1
        fi
        
        IMAGE_PULL_POLICY="Always"
        ;;
    
    4)
        print_warning "Skipping image push"
        FULL_IMAGE_NAME="${IMAGE_NAME}:${IMAGE_TAG}"
        IMAGE_PULL_POLICY="IfNotPresent"
        ;;
    
    *)
        print_error "Invalid choice"
        exit 1
        ;;
esac

echo ""
echo "🔐 Step 3: Creating Kubernetes Secrets"
echo "======================================"

# Check if secrets already exist
if kubectl get secret file-importer-secrets -n ${NAMESPACE} &> /dev/null; then
    print_warning "Secrets already exist"
    read -p "Do you want to recreate them? (y/N): " recreate
    if [[ $recreate =~ ^[Yy]$ ]]; then
        kubectl delete secret file-importer-secrets -n ${NAMESPACE}
        kubectl apply -f k8s/secrets.yaml
        print_success "Secrets recreated"
    else
        print_warning "Using existing secrets"
    fi
else
    kubectl apply -f k8s/secrets.yaml
    print_success "Secrets created"
fi

echo ""
echo "📝 Step 4: Updating Deployment Manifest"
echo "======================================="

# Create temporary deployment file with correct image
TEMP_DEPLOYMENT="/tmp/deployment-temp.yaml"
cp k8s/deployment-production.yaml ${TEMP_DEPLOYMENT}

# Update image name and pull policy
sed -i "s|image: file-importer-go:v1.0.0|image: ${FULL_IMAGE_NAME}|g" ${TEMP_DEPLOYMENT}
sed -i "s|imagePullPolicy: IfNotPresent|imagePullPolicy: ${IMAGE_PULL_POLICY}|g" ${TEMP_DEPLOYMENT}

print_success "Deployment manifest updated"

echo ""
echo "🚀 Step 5: Deploying to Kubernetes"
echo "=================================="

# Apply deployment
if kubectl apply -f ${TEMP_DEPLOYMENT}; then
    print_success "Deployment applied"
else
    print_error "Deployment failed"
    rm ${TEMP_DEPLOYMENT}
    exit 1
fi

# Clean up temp file
rm ${TEMP_DEPLOYMENT}

echo ""
echo "⏳ Step 6: Waiting for Deployment"
echo "================================"

echo "Waiting for pods to be ready..."
if kubectl wait --for=condition=ready pod -l app=file-importer-go -n ${NAMESPACE} --timeout=300s; then
    print_success "Deployment ready!"
else
    print_error "Deployment timeout - checking status..."
    kubectl get pods -l app=file-importer-go -n ${NAMESPACE}
    echo ""
    echo "View logs with: kubectl logs -f deployment/file-importer-go"
    exit 1
fi

echo ""
echo "✅ Step 7: Verification"
echo "======================"

# Get pod status
POD_NAME=$(kubectl get pods -l app=file-importer-go -n ${NAMESPACE} -o jsonpath='{.items[0].metadata.name}')
print_success "Pod running: ${POD_NAME}"

# Show pod details
echo ""
kubectl get pods -l app=file-importer-go -n ${NAMESPACE}

echo ""
echo "🎉 DEPLOYMENT SUCCESSFUL!"
echo "========================"
echo ""
echo "📊 Next Steps:"
echo ""
echo "  View logs:"
echo "    kubectl logs -f deployment/file-importer-go"
echo ""
echo "  Check health:"
echo "    kubectl port-forward deployment/file-importer-go 8080:8080"
echo "    curl http://localhost:8080/health"
echo ""
echo "  Access pod shell:"
echo "    kubectl exec -it ${POD_NAME} -- /bin/sh"
echo ""
echo "  Monitor resources:"
echo "    kubectl top pod ${POD_NAME}"
echo ""
echo "  View events:"
echo "    kubectl get events --sort-by='.lastTimestamp' | grep file-importer"
echo ""

print_success "File Importer Go is now running in Kubernetes! 🚀"
