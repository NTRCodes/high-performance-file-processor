#!/bin/bash

echo "🔍 File Importer Go - Issue Diagnosis"
echo "======================================"
echo ""

# Check which deployment is running
echo "1️⃣ Current Deployment Configuration:"
echo "   -----------------------------------"
kubectl get deployment file-importer-go -o yaml | grep -A 5 "image:"
echo ""

# Check pod status
echo "2️⃣ Pod Status:"
echo "   -----------"
kubectl get pods -l app=file-importer-go -o wide
echo ""

# Check pod events
echo "3️⃣ Recent Pod Events:"
echo "   ------------------"
kubectl get events --field-selector involvedObject.kind=Pod --sort-by='.lastTimestamp' | grep file-importer | tail -10
echo ""

# Check pod restarts
echo "4️⃣ Pod Restart Count:"
echo "   ------------------"
kubectl get pods -l app=file-importer-go -o jsonpath='{.items[0].status.containerStatuses[0].restartCount}'
echo " restarts"
echo ""

# Check last termination reason
echo "5️⃣ Last Termination Reason:"
echo "   ------------------------"
kubectl get pods -l app=file-importer-go -o jsonpath='{.items[0].status.containerStatuses[0].lastState.terminated}' | jq '.'
echo ""

# Check current logs
echo "6️⃣ Recent Logs (last 30 lines):"
echo "   ----------------------------"
kubectl logs -l app=file-importer-go --tail=30
echo ""

# Check previous crash logs
echo "7️⃣ Previous Crash Logs (if available):"
echo "   ------------------------------------"
kubectl logs -l app=file-importer-go --previous --tail=30 2>/dev/null || echo "   No previous logs available"
echo ""

# Check service endpoints
echo "8️⃣ Service Endpoints:"
echo "   -----------------"
kubectl get endpoints file-importer-go-service
echo ""

# Check secrets
echo "9️⃣ Secrets Status:"
echo "   --------------"
kubectl get secret file-importer-secrets -o jsonpath='{.data}' | jq 'keys'
echo ""

# Check resource usage
echo "🔟 Resource Usage:"
echo "   --------------"
kubectl top pod -l app=file-importer-go 2>/dev/null || echo "   Metrics not available (pod may be crashing)"
echo ""

# Diagnosis summary
echo "📊 DIAGNOSIS SUMMARY:"
echo "   ==================="
echo ""

# Check if using wrong deployment
IMAGE=$(kubectl get deployment file-importer-go -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null)
if [[ "$IMAGE" == "file-importer-go:v1.0.0" ]]; then
    echo "   ⚠️  ISSUE FOUND: Using local/stub image instead of production image"
    echo "   ✅  SOLUTION: Run ./fix-deployment.sh to use production deployment"
elif [[ "$IMAGE" == "nirogeloss/file-importer-go:v1.0.0" ]]; then
    echo "   ✅  Using correct production image"
    echo "   🔍  Issue may be with configuration or resources"
else
    echo "   ❓  Unknown image: $IMAGE"
fi
echo ""

# Check restart count
RESTARTS=$(kubectl get pods -l app=file-importer-go -o jsonpath='{.items[0].status.containerStatuses[0].restartCount}' 2>/dev/null)
if [[ "$RESTARTS" -gt 10 ]]; then
    echo "   ⚠️  High restart count ($RESTARTS) - CrashLoopBackOff detected"
    echo "   🔍  Check logs above for error patterns"
fi
echo ""

echo "📋 Recommended Actions:"
echo "   --------------------"
echo "   1. Review the logs above for error messages"
echo "   2. Check if using correct deployment: k8s/deployment-production.yaml"
echo "   3. Verify secrets are properly configured"
echo "   4. Run ./fix-deployment.sh if using wrong deployment"
echo "   5. Check database connectivity and timeouts"
echo ""

