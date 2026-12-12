# NEJEN's default firewall stance: outbound traffic is unrestricted,
# inbound is dropped unless a rule below opens it.
if ! command -v ufw >/dev/null 2>&1; then
  echo "nejen: ufw is not installed, so this machine has no firewall (install ufw, then rerun this script)"
  notify-send "􀀣  No Firewall" "ufw is not installed, so nothing filters incoming connections. Install ufw, then run nejen doctor." -u critical
  exit 0
fi

sudo ufw default deny incoming
sudo ufw default allow outgoing

# LocalSend discovers and transfers over 53317 on both protocols.
sudo ufw allow 53317/tcp
sudo ufw allow 53317/udp

# Containers resolve names through the DNS stub on the Docker bridge;
# without this rule the deny-incoming default silently breaks their DNS.
docker_cfg=/etc/docker/daemon.json
docker_dns=172.17.0.1
if [ -r "$docker_cfg" ]; then
  cfg=$(tr -d '\n' <"$docker_cfg")
  dns=$(grep -oE '"dns"[[:space:]]*:[[:space:]]*\[[^]]*' <<<"$cfg" | grep -oE '([0-9]{1,3}\.){3}[0-9]{1,3}' | head -n1)
  bip=$(grep -oE '"bip"[[:space:]]*:[[:space:]]*"[0-9.]+' <<<"$cfg" | grep -oE '([0-9]{1,3}\.){3}[0-9]{1,3}' | head -n1)
  docker_dns=${dns:-${bip:-$docker_dns}}
fi
for src in 172.16.0.0/12 192.168.0.0/16; do
  for proto in udp tcp; do
    sudo ufw allow in proto "$proto" from "$src" to "$docker_dns" port 53 comment 'nejen: docker container dns'
  done
done

# Activate now and on every subsequent boot.
sudo ufw --force enable
sudo systemctl enable ufw

# Published ports bypass ufw, so Docker binds them to loopback by default:
# "ip" for the default bridge, default-network-opts for compose networks.
if command -v dockerd >/dev/null 2>&1; then
  if [ ! -s "$docker_cfg" ] || [ "$(tr -d '[:space:]' <"$docker_cfg")" = "{}" ]; then
    sudo mkdir -p /etc/docker
    sudo tee "$docker_cfg" >/dev/null <<'EOF'
{
    "ip": "127.0.0.1",
    "default-network-opts": {
        "bridge": {
            "com.docker.network.bridge.host_binding_ipv4": "127.0.0.1"
        }
    }
}
EOF
    echo "nejen: Docker will publish container ports on 127.0.0.1 (applies after: sudo systemctl restart docker)"
  elif ! grep -q 'host_binding_ipv4' "$docker_cfg"; then
    echo "nejen: $docker_cfg already exists; nejen doctor shows the settings that keep Docker ports off the network"
  fi
fi

if command -v ufw-docker >/dev/null 2>&1; then
  sudo ufw-docker install
  sudo ufw reload
fi
