#!/bin/bash
set -e

# Cleanup script for Hub registry - deletes all namespaces, resources, and releases
#
# Public releases cannot be deleted. Their resources and namespaces are kept,
# and every item that could not be deleted is reported.

source "$(dirname "$0")/lib.sh"

HUB_URL="${HUB_URL:-http://hub.cruciblehq.xyz:8080}"

# Number of releases, resources, and namespaces that could not be deleted
failed=0

echo "Starting cleanup..."

# Get all namespaces
namespace_list=$(list_all "$HUB_URL/namespaces" namespaces)
namespaces=$(jq -r '.[].name' <<<"$namespace_list")

if [[ -z "$namespaces" ]]; then
    echo "No namespaces found."
    exit 0
fi

# Process each namespace
for namespace in $namespaces; do
    echo ""
    echo "Processing namespace: $namespace"
    namespace_kept=false

    # Get all resources in this namespace
    if ! resource_list=$(list_all "$HUB_URL/namespaces/$namespace/resources" resources); then
        echo "  Skipping namespace $namespace: its resources could not be listed" >&2
        failed=$((failed + 1))
        continue
    fi
    resources=$(jq -r '.[].name' <<<"$resource_list")

    if [[ -z "$resources" ]]; then
        echo "  No resources in namespace $namespace"
    fi

    for resource in $resources; do
        echo "  Processing resource: $resource"
        resource_kept=false

        # Get all releases for this resource
        if ! release_list=$(list_all "$HUB_URL/namespaces/$namespace/resources/$resource/releases" releases); then
            echo "    Skipping resource $resource: its releases could not be listed" >&2
            failed=$((failed + 1))
            namespace_kept=true
            continue
        fi
        releases=$(jq -r '.[] | "\(.version) \(.public == true)"' <<<"$release_list")

        if [[ -z "$releases" ]]; then
            echo "    No releases found"
        fi

        while read -r version public; do
            if [[ -z "$version" ]]; then
                continue
            fi
            if [[ "$public" == "true" ]]; then
                echo "    Release $version is public and cannot be deleted" >&2
                failed=$((failed + 1))
                resource_kept=true
                continue
            fi
            echo "    Deleting release: $version"
            if ! hub_delete "$HUB_URL/namespaces/$namespace/resources/$resource/releases/$version"; then
                failed=$((failed + 1))
                resource_kept=true
            fi
        done <<<"$releases"

        if [[ "$resource_kept" == true ]]; then
            echo "    Skipping resource $resource: some of its releases remain" >&2
            failed=$((failed + 1))
            namespace_kept=true
            continue
        fi

        # Delete the resource
        echo "    Deleting resource: $resource"
        if ! hub_delete "$HUB_URL/namespaces/$namespace/resources/$resource"; then
            failed=$((failed + 1))
            namespace_kept=true
        fi
    done

    if [[ "$namespace_kept" == true ]]; then
        echo "  Skipping namespace $namespace: some of its resources remain" >&2
        failed=$((failed + 1))
        continue
    fi

    # Delete the namespace
    echo "  Deleting namespace: $namespace"
    if ! hub_delete "$HUB_URL/namespaces/$namespace"; then
        failed=$((failed + 1))
    fi
done

echo ""
if [[ $failed -eq 0 ]]; then
    echo "Cleanup complete. All namespaces, resources, and releases deleted."
else
    echo "Cleanup finished; $failed items could not be deleted." >&2
    exit 1
fi
