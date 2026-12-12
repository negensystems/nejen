#!/bin/bash
# Install NEJEN pacman hooks to the system

set -euo pipefail

HOOKS_DIR="/etc/pacman.d/hooks"
REPO_HOOKS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../system/hooks" && pwd)"

echo "=== Deploying NEJEN Pacman Hooks ==="

# Ensure hooks directory exists
sudo mkdir -p "$HOOKS_DIR"

# Installed as-is: hooks run as root, so they must never point into this tree.
for hook in "$REPO_HOOKS_DIR"/*.hook; do
  echo "Installing $(basename "$hook")..."
  sudo install -m644 -o root -g root "$hook" "$HOOKS_DIR/"
done

# Run them once to ensure current system is branded/ready
echo "Applying initial branding fixes..."
sudo sed -i 's/PRETTY_NAME="Arch Linux"/PRETTY_NAME="NEJEN Arch Linux"/g; s/NAME="Arch Linux"/NAME="NEJEN Arch Linux"/g' /usr/lib/os-release

echo "NEJEN Pacman hooks successfully deployed."
