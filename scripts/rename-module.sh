#!/usr/bin/env bash
set -euo pipefail

OLD_USER="${1:-}"
NEW_USER="${2:-}"

if [ -z "$OLD_USER" ] || [ -z "$NEW_USER" ]; then
  echo "Usage: $0 <old-github-user> <new-github-user>"
  echo ""
  echo "Examples:"
  echo "  $0 dev-subhadeep my-new-username"
  echo "  $0 dev-subhadeep some-org"
  exit 1
fi

REPO="gogetpdf"
OLD_PATH="github.com/$OLD_USER/$REPO"
NEW_PATH="github.com/$NEW_USER/$REPO"

echo "Renaming module from $OLD_PATH -> $NEW_PATH"

# Update go.mod module line
sed -i "s|^module $OLD_PATH$|module $NEW_PATH|" go.mod

# Update all import references in .go files
find . -name '*.go' -exec sed -i "s|\"$OLD_PATH/|\"$NEW_PATH/|g" {} +

echo "Done. Run 'go build ./...' to verify."
