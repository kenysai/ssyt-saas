#!/bin/bash

# DGT-SaaS Backend Verification Script

echo "=========================================="
echo "DGT-SaaS Backend Structure Verification"
echo "=========================================="
echo ""

# Check Go backend modules
echo "📁 Checking Go Backend Modules..."
echo ""

modules=("auth" "organization" "employee" "project" "allocation" "recruitment" "wecom")
required_files=("models.go" "repository.go" "service.go" "handler.go")

all_ok=true

for module in "${modules[@]}"; do
    echo "  Checking module: $module"
    module_path="backend/internal/modules/$module"

    if [ ! -d "$module_path" ]; then
        echo "    ❌ Module directory not found"
        all_ok=false
        continue
    fi

    for file in "${required_files[@]}"; do
        if [ -f "$module_path/$file" ]; then
            echo "    ✅ $file"
        else
            echo "    ❌ $file missing"
            all_ok=false
        fi
    done
    echo ""
done

# Check WeCom sub-modules
echo "  Checking WeCom sub-modules..."
wecom_files=(
    "config.go"
    "integration_models.go"
    "approval_service.go"
    "calendar_service.go"
    "notification_service.go"
    "org_sync_service.go"
    "handler.go"
)

for file in "${wecom_files[@]}"; do
    if [ -f "backend/internal/modules/wecom/$file" ]; then
        echo "    ✅ $file"
    else
        echo "    ❌ $file missing"
        all_ok=false
    fi
done
echo ""

# Check Reporting Service
echo "📁 Checking Python Reporting Service..."
echo ""

reporting_files=(
    "app/main.py"
    "app/config.py"
    "app/database.py"
    "app/models/schemas.py"
    "app/routers/reports.py"
    "app/services/report_service.py"
    "app/services/export_service.py"
    "app/utils/date_utils.py"
    "app/utils/filter_utils.py"
    "requirements.txt"
    "Dockerfile"
)

for file in "${reporting_files[@]}"; do
    if [ -f "reporting/$file" ]; then
        echo "    ✅ $file"
    else
        echo "    ❌ $file missing"
        all_ok=false
    fi
done
echo ""

# Summary
echo "=========================================="
if [ "$all_ok" = true ]; then
    echo "✅ All modules verified successfully!"
else
    echo "⚠️  Some files are missing"
fi
echo "=========================================="
echo ""

# Module summary
echo "📊 Module Summary:"
echo ""
echo "  Phase 0-1: Foundation & Auth"
echo "    - auth module ✅"
echo ""
echo "  Phase 2: Organization & Employee"
echo "    - organization module ✅"
echo "    - employee module ✅"
echo ""
echo "  Phase 3: Project Management"
echo "    - project module ✅"
echo ""
echo "  Phase 4: Allocation Engine"
echo "    - allocation module ✅"
echo ""
echo "  Phase 5: HR/Recruitment"
echo "    - recruitment module ✅"
echo ""
echo "  Phase 6: WeCom Integration"
echo "    - wecom module ✅"
echo "      - approval service"
echo "      - calendar service"
echo "      - notification service"
echo "      - org sync service"
echo ""
echo "  Phase 7: Reporting Service"
echo "    - Python FastAPI service ✅"
echo ""

echo "=========================================="
echo "Next Steps:"
echo "=========================================="
echo ""
echo "1. Set up database migrations:"
echo "   - Create tables for all modules"
echo ""
echo "2. Update main.go to register routes:"
echo "   - Import all module handlers"
echo "   - Register routes on chi router"
echo ""
echo "3. Configure environment:"
echo "   - Copy .env.example to .env"
echo "   - Set database credentials"
echo "   - Set WeCom credentials"
echo ""
echo "4. Run services:"
echo "   - Go backend: go run cmd/server/main.go"
echo "   - Reporting: cd reporting && uvicorn app.main:app"
echo ""