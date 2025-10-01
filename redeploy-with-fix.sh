#!/bin/bash

echo "🔧 Redeploying File Importer with Liveness Probe Fix"
echo "====================================================="
echo ""
echo "📋 Issue: Liveness probe was killing pod during long database operations"
echo "✅ Fix: Increased liveness probe tolerance to 20 minutes"
echo ""

# Step 1: Delete the current deployment
echo "1️⃣ Removing current deployment..."
kubectl delete deployment file-importer-go
echo "   Waiting for pod to terminate..."
kubectl wait --for=delete pod -l app=file-importer-go --timeout=60s 2>/dev/null || true
echo ""

# Step 2: Apply the fixed deployment
echo "2️⃣ Applying fixed deployment..."
kubectl apply -f k8s/deployment-production.yaml
echo ""

# Step 3: Wait for deployment to be ready
echo "3️⃣ Waiting for deployment to be ready..."
echo "   (This may take up to 2 minutes...)"
kubectl wait --for=condition=available --timeout=120s deployment/file-importer-go
echo ""

# Step 4: Check pod status
echo "4️⃣ Pod status:"
kubectl get pods -l app=file-importer-go -o wide
echo ""

# Step 5: Show the new liveness probe configuration
echo "5️⃣ New liveness probe configuration:"
kubectl get deployment file-importer-go -o jsonpath='{.spec.template.spec.containers[0].livenessProbe}' | jq '.'
echo ""

# Step 6: Show recent logs
echo "6️⃣ Recent logs (waiting 15 seconds for startup)..."
sleep 15
kubectl logs -l app=file-importer-go --tail=30
echo ""

echo "✅ Deployment complete!"
echo ""
echo "📊 New Configuration:"
echo "   • Liveness probe initial delay: 60 seconds"
echo "   • Liveness probe check interval: 60 seconds"
echo "   • Liveness probe failure threshold: 20 failures"
echo "   • Total tolerance: ~20 minutes of consecutive failures"
echo ""
echo "📋 Monitoring commands:"
echo "   • Watch logs:    kubectl logs -l app=file-importer-go -f"
echo "   • Check health:  kubectl port-forward svc/file-importer-go-service 8080:8080"
echo "                    curl http://localhost:8080/health"
echo "   • Check stats:   curl http://localhost:8080/stats"
echo "   • Pod status:    kubectl get pods -l app=file-importer-go"
echo ""

