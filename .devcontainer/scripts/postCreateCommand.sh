#!/bin/bash
set -euo pipefail

sudo chown -R vscode:vscode /home/vscode/.pi

curl -fsSL https://pi.dev/install.sh | sh

sudo apt update -y
sudo apt install xclip -y
