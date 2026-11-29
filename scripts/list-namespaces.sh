#!/bin/bash
set -e

# Lists all namespaces from the Hub registry.
#
# Usage:
#   ./scripts/list-namespaces.sh [hub-url]
#
# Arguments:
#   hub-url: Optional Hub URL (defaults to http://hub.cruciblehq.xyz:8080)
#
# Examples:
#   ./scripts/list-namespaces.sh
#   ./scripts/list-namespaces.sh http://hub.cruciblehq.xyz:8080

source "$(dirname "$0")/lib.sh"

HUB_URL=${1:-http://hub.cruciblehq.xyz:8080}

echo "Fetching namespaces from $HUB_URL..."
echo ""

NAMESPACES=$(list_all "$HUB_URL/namespaces" namespaces)

jq '{namespaces: .}' <<<"$NAMESPACES"
COUNT=$(jq 'length' <<<"$NAMESPACES")
echo ""
echo "Total namespaces: $COUNT"
