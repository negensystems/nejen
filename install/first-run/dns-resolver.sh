# Hand DNS lookups to systemd-resolved, as the Arch wiki recommends.
set -e

echo "Pointing /etc/resolv.conf at the systemd-resolved stub"

# Enabled first: without the service the link below dangles and nothing resolves.
sudo systemctl enable --now systemd-resolved.service
sudo ln -sf /run/systemd/resolve/stub-resolv.conf /etc/resolv.conf

# LLMNR trusts the first reply from anyone on the local network.
echo "Turning off LLMNR in systemd-resolved"
sudo mkdir -p /etc/systemd/resolved.conf.d
printf '[Resolve]\nLLMNR=no\n' | sudo tee /etc/systemd/resolved.conf.d/10-nejen-no-llmnr.conf >/dev/null
sudo systemctl try-restart systemd-resolved.service
