# Hand DNS lookups to systemd-resolved: /etc/resolv.conf becomes a symlink
# to the stub resolver, which is the setup the Arch wiki recommends for
# systemd-resolved (see Systemd-resolved on the wiki).
echo "Pointing /etc/resolv.conf at the systemd-resolved stub"

sudo ln -sf /run/systemd/resolve/stub-resolv.conf /etc/resolv.conf

# LLMNR trusts the first reply from anyone on the local network.
echo "Turning off LLMNR in systemd-resolved"
sudo mkdir -p /etc/systemd/resolved.conf.d
printf '[Resolve]\nLLMNR=no\n' | sudo tee /etc/systemd/resolved.conf.d/10-nejen-no-llmnr.conf >/dev/null
sudo systemctl try-restart systemd-resolved.service
