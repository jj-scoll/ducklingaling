#!/bin/bash
#
# validate_stubs.sh - Validate ducklingaling type stubs
#
# This script runs multiple validation checks on the type stub files
# to ensure they are correct and complete.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

echo "================================================"
echo "ducklingaling Type Stub Validation"
echo "================================================"
echo ""

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if mypy is installed
if ! command -v mypy &> /dev/null; then
    echo -e "${RED}Error: mypy is not installed${NC}"
    echo "Install with: pip install mypy"
    exit 1
fi

echo "Installed tools:"
echo "  mypy: $(mypy --version)"
echo ""

# 1. Check stub files with mypy
echo "================================================"
echo "1. Checking type stub syntax with mypy"
echo "================================================"
echo ""

STUB_FILES=(
    "__init__.pyi"
    "ducklingaling.pyi"
    "connection.pyi"
    "cursor.pyi"
    "pool.pyi"
    "async_.pyi"
    "pandas_ext.pyi"
)

all_valid=true

for stub in "${STUB_FILES[@]}"; do
    echo -n "  Checking $stub... "
    if mypy --config-file=mypy.ini "$stub" 2>&1 | grep -q "Success"; then
        echo -e "${GREEN}OK${NC}"
    else
        echo -e "${RED}FAILED${NC}"
        mypy --config-file=mypy.ini "$stub"
        all_valid=false
    fi
done

echo ""

# 2. Check examples.py with strict mode
echo "================================================"
echo "2. Type checking examples.py (strict mode)"
echo "================================================"
echo ""

if mypy --config-file=mypy.ini --strict examples.py; then
    echo -e "${GREEN}Examples passed strict type checking${NC}"
else
    echo -e "${RED}Examples failed type checking${NC}"
    all_valid=false
fi

echo ""

# 3. Check for common issues
echo "================================================"
echo "3. Checking for common type stub issues"
echo "================================================"
echo ""

check_issue() {
    local description="$1"
    local pattern="$2"
    local files="$3"

    echo -n "  $description... "
    if grep -r "$pattern" $files > /dev/null 2>&1; then
        echo -e "${YELLOW}WARNING${NC}"
        grep -rn "$pattern" $files
    else
        echo -e "${GREEN}OK${NC}"
    fi
}

check_issue "Checking for 'Any' usage without import" "\\bAny\\b" "*.pyi" || true
check_issue "Checking for missing __future__ imports" "^from __future__" "*.pyi" || true
check_issue "Checking for untyped function parameters" "def.*\\(.*\\):" "*.pyi" || true

echo ""

# 4. Check DB-API 2.0 compliance
echo "================================================"
echo "4. Checking DB-API 2.0 compliance"
echo "================================================"
echo ""

check_api_element() {
    local element="$1"
    local file="$2"
    echo -n "  Checking for $element... "
    if grep -q "^$element:" "$file" || grep -q "^def $element" "$file" || grep -q "^class $element" "$file"; then
        echo -e "${GREEN}Found${NC}"
    else
        echo -e "${RED}Missing${NC}"
        all_valid=false
    fi
}

# Module-level attributes
check_api_element "apilevel" "ducklingaling.pyi"
check_api_element "threadsafety" "ducklingaling.pyi"
check_api_element "paramstyle" "ducklingaling.pyi"

# Core functions
check_api_element "connect" "ducklingaling.pyi"

# Type objects
check_api_element "STRING" "ducklingaling.pyi"
check_api_element "BINARY" "ducklingaling.pyi"
check_api_element "NUMBER" "ducklingaling.pyi"
check_api_element "DATETIME" "ducklingaling.pyi"
check_api_element "ROWID" "ducklingaling.pyi"

# Exceptions
check_api_element "Error" "ducklingaling.pyi"
check_api_element "DatabaseError" "ducklingaling.pyi"
check_api_element "InterfaceError" "ducklingaling.pyi"

# Connection methods
check_api_element "close" "connection.pyi"
check_api_element "commit" "connection.pyi"
check_api_element "rollback" "connection.pyi"
check_api_element "cursor" "connection.pyi"

# Cursor methods
check_api_element "execute" "cursor.pyi"
check_api_element "executemany" "cursor.pyi"
check_api_element "fetchone" "cursor.pyi"
check_api_element "fetchmany" "cursor.pyi"
check_api_element "fetchall" "cursor.pyi"

echo ""

# 5. Check PEP 561 compliance
echo "================================================"
echo "5. Checking PEP 561 compliance"
echo "================================================"
echo ""

echo -n "  Checking for py.typed marker... "
if [ -f "py.typed" ]; then
    echo -e "${GREEN}Found${NC}"
else
    echo -e "${RED}Missing${NC}"
    all_valid=false
fi

echo -n "  Checking __init__.pyi... "
if [ -f "__init__.pyi" ]; then
    echo -e "${GREEN}Found${NC}"
else
    echo -e "${RED}Missing${NC}"
    all_valid=false
fi

echo ""

# Summary
echo "================================================"
echo "Validation Summary"
echo "================================================"
echo ""

if [ "$all_valid" = true ]; then
    echo -e "${GREEN}All checks passed!${NC}"
    echo ""
    echo "The type stubs are valid and ready for use."
    exit 0
else
    echo -e "${RED}Some checks failed.${NC}"
    echo ""
    echo "Please review the errors above and fix the type stubs."
    exit 1
fi
