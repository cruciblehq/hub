#!/bin/bash
set -e

# Lists all resources from the Hub registry with details.
#
# Usage:
#   ./scripts/list-resources.sh [options]
#
# Options:
#   --hub-url <url>       Hub URL (defaults to http://hub.cruciblehq.xyz:8080)
#   --namespace <name>    Filter by namespace
#   --type <type>         Filter by resource type (service|template|widget)
#
# Examples:
#   ./scripts/list-resources.sh
#   ./scripts/list-resources.sh --namespace cruciblehq
#   ./scripts/list-resources.sh --type service
#   ./scripts/list-resources.sh --namespace cruciblehq --type service

source "$(dirname "$0")/lib.sh"

# Default values
HUB_URL="http://hub.cruciblehq.xyz:8080"
NAMESPACE=""
TYPE=""

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --hub-url)
            HUB_URL="$2"
            shift 2
            ;;
        --namespace)
            NAMESPACE="$2"
            shift 2
            ;;
        --type)
            TYPE="$2"
            shift 2
            ;;
        -h|--help)
            grep "^#" "$0" | sed 's/^# \?//'
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            echo "Use --help for usage information" >&2
            exit 1
            ;;
    esac
done

echo "Fetching resources from $HUB_URL..."
if [[ -n "$NAMESPACE" ]]; then
    echo "  Namespace: $NAMESPACE"
fi
if [[ -n "$TYPE" ]]; then
    echo "  Type: $TYPE"
fi
echo ""

# If namespace is specified, query that namespace
if [[ -n "$NAMESPACE" ]]; then
    RESOURCES=$(list_all "$HUB_URL/namespaces/$NAMESPACE/resources" resources)
    
    # Filter by type if specified
    if [[ -n "$TYPE" ]]; then
        RESOURCES=$(jq -c --arg type "$TYPE" 'map(select(.type == $type))' <<<"$RESOURCES")
    fi
    
    jq '{resources: .}' <<<"$RESOURCES"
    RESOURCE_COUNT=$(jq 'length' <<<"$RESOURCES")
    echo ""
    echo "Total resources: $RESOURCE_COUNT"
else
    # List all namespaces first
    NAMESPACES=$(list_all "$HUB_URL/namespaces" namespaces)
    
    # Extract namespace names
    NAMESPACE_LIST=$(jq -r '.[].name' <<<"$NAMESPACES")
    
    # Collect all resources; namespaces that cannot be listed are reported and skipped
    ALL_RESOURCES="[]"
    for NS in $NAMESPACE_LIST; do
        if RESOURCES=$(list_all "$HUB_URL/namespaces/$NS/resources" resources); then
            ALL_RESOURCES=$(printf '%s\n%s\n' "$ALL_RESOURCES" "$RESOURCES" | jq -cs '.[0] + .[1]')
        fi
    done
    
    # Filter by type if specified
    if [[ -n "$TYPE" ]]; then
        ALL_RESOURCES=$(echo "$ALL_RESOURCES" | jq --arg type "$TYPE" 'map(select(.type == $type))')
    fi
    
    # Output results
    echo "$ALL_RESOURCES" | jq '.'
    RESOURCE_COUNT=$(echo "$ALL_RESOURCES" | jq 'length')
    echo ""
    echo "Total resources: $RESOURCE_COUNT"
fi
