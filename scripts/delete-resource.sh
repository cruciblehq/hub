#!/bin/bash
set -e

# Deletes a resource and all its releases from the Hub registry.
#
# Public releases cannot be deleted. If the resource has any, only the other
# releases are deleted and the resource is kept.
#
# Usage:
#   ./scripts/delete-resource.sh <namespace> <resource> [options]
#
# Arguments:
#   namespace: The namespace containing the resource
#   resource:  The name of the resource to delete
#
# Options:
#   --hub-url <url>   Hub URL (defaults to http://hub.cruciblehq.xyz:8080)
#   --yes             Skip confirmation prompt
#
# Examples:
#   ./scripts/delete-resource.sh cruciblehq my-service
#   ./scripts/delete-resource.sh cruciblehq my-service --yes
#   ./scripts/delete-resource.sh cruciblehq my-service --hub-url http://localhost:8080

source "$(dirname "$0")/lib.sh"

if [[ $# -lt 2 ]]; then
    echo "Error: namespace and resource name required" >&2
    echo "Usage: $0 <namespace> <resource> [options]" >&2
    exit 1
fi

NAMESPACE=$1
RESOURCE=$2
shift 2

HUB_URL="http://hub.cruciblehq.xyz:8080"
SKIP_CONFIRM=false

while [[ $# -gt 0 ]]; do
    case $1 in
        --hub-url)
            HUB_URL="$2"
            shift 2
            ;;
        --yes|-y)
            SKIP_CONFIRM=true
            shift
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

# Fetch releases to show what will be deleted
RELEASE_LIST=$(list_all "$HUB_URL/namespaces/$NAMESPACE/resources/$RESOURCE/releases" releases)
RELEASE_COUNT=$(jq 'length' <<<"$RELEASE_LIST")
PUBLIC_COUNT=$(jq 'map(select(.public == true)) | length' <<<"$RELEASE_LIST")

echo "Resource: $NAMESPACE/$RESOURCE"
echo "Releases: $RELEASE_COUNT"
jq -r '.[] | "  \(.version)" + (if .public == true then " (public)" else "" end)' <<<"$RELEASE_LIST"
echo ""

if [[ "$PUBLIC_COUNT" -gt 0 ]]; then
    echo "$PUBLIC_COUNT public releases cannot be deleted, so the resource will be kept." >&2
    echo ""
    PROMPT="Delete the releases that are not public? [y/N] "
else
    PROMPT="Delete this resource and all its releases? [y/N] "
fi

# Confirm deletion
if [[ "$SKIP_CONFIRM" == false ]]; then
    read -r -p "$PROMPT" confirm
    if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
        echo "Aborted"
        exit 0
    fi
fi

# Delete all releases that are not public first
FAILED=0
while read -r version; do
    if [[ -z "$version" ]]; then
        continue
    fi
    echo "Deleting release $version..."
    if ! hub_delete "$HUB_URL/namespaces/$NAMESPACE/resources/$RESOURCE/releases/$version"; then
        FAILED=$((FAILED + 1))
    fi
done <<<"$(jq -r '.[] | select(.public != true) | .version' <<<"$RELEASE_LIST")"

if [[ "$PUBLIC_COUNT" -gt 0 || "$FAILED" -gt 0 ]]; then
    echo "Resource '$NAMESPACE/$RESOURCE' kept: $PUBLIC_COUNT public releases, $FAILED failed deletes" >&2
    exit 1
fi

# Delete the resource
echo "Deleting resource '$NAMESPACE/$RESOURCE'..."
if hub_delete "$HUB_URL/namespaces/$NAMESPACE/resources/$RESOURCE"; then
    echo "Resource '$NAMESPACE/$RESOURCE' deleted successfully"
else
    exit 1
fi
