#!/bin/bash

# Helpers shared by the Hub scripts. Source this file; do not run it.
#
#   source "$(dirname "$0")/lib.sh"

# Prints a failed response to stderr.
#
# Usage: print_http_error <http_code> <body>
#
# Shows the error code and message when the body is a Hub error, and the raw
# body otherwise. Status 000 means curl could not reach the Hub.
print_http_error() {
    local http_code=$1 body=$2
    if [[ "$http_code" == "000" ]]; then
        echo "  Error: could not connect to the Hub. Make sure the Hub server is running." >&2
        return
    fi
    echo "  Error: HTTP $http_code" >&2
    if [[ -n "$body" ]]; then
        jq -r 'if type == "object" and has("code") then "  \(.code): \(.message)" else error end' <<<"$body" >&2 2>/dev/null \
            || echo "  $body" >&2
    fi
}

# Prints every item of a paginated Hub list as one compact JSON array.
#
# Usage: list_all <url> <items_key>
#
# items_key is the list field of each page: namespaces, resources, or releases.
# Pages of up to 1000 items are fetched until next_cursor is empty. On failure,
# prints the error to stderr and returns 1.
list_all() {
    local url=$1 key=$2
    local accept="application/vnd.crucible.registry.${key%s}-list.v0+json"
    local items='[]' cursor='' page_url response http_code body
    while :; do
        page_url="$url?limit=1000"
        if [[ -n "$cursor" ]]; then
            page_url="$page_url&cursor=$(jq -rn --arg c "$cursor" '$c|@uri')"
        fi
        response=$(curl -s -X GET "$page_url" -H "Accept: $accept" -w '\n%{http_code}' --max-time 30) || true
        http_code=${response##*$'\n'}
        body=${response%$'\n'*}
        if [[ "$http_code" != "200" ]]; then
            echo "Error: could not list $url" >&2
            print_http_error "$http_code" "$body"
            return 1
        fi
        items=$(printf '%s\n%s\n' "$items" "$body" | jq -cs --arg k "$key" '.[0] + (.[1][$k] // [])') || return 1
        cursor=$(jq -r '.next_cursor // empty' <<<"$body") || return 1
        if [[ -z "$cursor" ]]; then
            break
        fi
    done
    printf '%s\n' "$items"
}

# Sends a DELETE request to url.
#
# Usage: hub_delete <url>
#
# Returns 0 on a 2xx status. Otherwise prints the error to stderr and returns 1.
hub_delete() {
    local response http_code
    response=$(curl -s -X DELETE "$1" -w '\n%{http_code}' --max-time 30) || true
    http_code=${response##*$'\n'}
    if [[ "$http_code" == 2?? ]]; then
        return 0
    fi
    print_http_error "$http_code" "${response%$'\n'*}"
    return 1
}
