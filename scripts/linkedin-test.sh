#!/usr/bin/env bash
# One LinkedIn guest-search GET. Use this before make up to see if the IP is 429ing.
set -euo pipefail

url="https://www.linkedin.com/jobs-guest/jobs/api/seeMoreJobPostings/search?keywords=Entry%20Level%20Insurance%20Agent&f_TPR=r84600&start=0"
ua="Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/109.0.0.0 Safari/537.36"

headers="$(mktemp)"
trap 'rm -f "$headers"' EXIT

code="$(curl -sS -o /dev/null -D "$headers" -w "%{http_code}" \
  -A "$ua" \
  --max-time 30 \
  "$url")"

retry_after="$(awk 'BEGIN{IGNORECASE=1} /^Retry-After:/ {sub(/\r$/, "", $2); print $2; exit}' "$headers")"

echo "LinkedIn guest search status: $code"
if [[ -n "$retry_after" ]]; then
  echo "Retry-After: $retry_after"
fi

case "$code" in
  200)
    echo "OK: LinkedIn accepted the request."
    exit 0
    ;;
  429)
    echo "RATE LIMITED: LinkedIn returned 429."
    exit 2
    ;;
  *)
    echo "UNEXPECTED: LinkedIn returned $code."
    exit 1
    ;;
esac
