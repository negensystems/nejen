if ping -c3 -W1 1.1.1.1 >/dev/null 2>&1; then
  notify-send "􀀽  Update System" "Run your first update from the hub: Super + N, then Update." -u critical -t 30000
else
  notify-send "􀀽  Update System" "Once you're online, update from the hub: Super + N, then Update." -u critical -t 30000
  notify-send "􀁰  Set Up Wi-Fi" "Open the Wi-Fi manager from the hub (Super + N). Tab moves, Space selects, ? shows help." -u critical -t 30000
fi
