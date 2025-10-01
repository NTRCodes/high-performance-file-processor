#!/bin/bash

# Quick setup script to configure GitHub username and push

echo "🚀 GitHub Setup for High-Performance File Processor"
echo "===================================================="
echo ""

# Get GitHub username
read -p "Enter your GitHub username: " GITHUB_USERNAME

if [ -z "$GITHUB_USERNAME" ]; then
    echo "❌ GitHub username cannot be empty"
    exit 1
fi

echo ""
echo "📝 Updating module name and imports..."

# Update go.mod
sed -i "s|YOUR_USERNAME|$GITHUB_USERNAME|g" go.mod

# Update all Go imports
find . -type f -name "*.go" -exec sed -i "s|YOUR_USERNAME|$GITHUB_USERNAME|g" {} \;

echo "✅ Updated Go module and imports"
echo ""

# Rename master to main
echo "📝 Renaming branch to main..."
git branch -m master main

# Show git status
echo "📊 Git status:"
git status

echo ""
echo "✅ Setup complete!"
echo ""
echo "📋 Next steps:"
echo ""
echo "1. Create GitHub repo:"
echo "   Go to: https://github.com/new"
echo "   Repository name: high-performance-file-processor"
echo "   Description: High-performance Go file processor with 22x improvement over Python - Kubernetes deployment"
echo "   Public repository"
echo "   Don't initialize with README (we already have one)"
echo ""
echo "2. Add remote and push:"
echo "   git remote add origin git@github.com:$GITHUB_USERNAME/high-performance-file-processor.git"
echo "   git push -u origin main"
echo ""
echo "3. Or use HTTPS:"
echo "   git remote add origin https://github.com/$GITHUB_USERNAME/high-performance-file-processor.git"
echo "   git push -u origin main"
echo ""

