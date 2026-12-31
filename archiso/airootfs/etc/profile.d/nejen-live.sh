if [ "$USER" = nejen ] && [ "$(tty)" = /dev/tty1 ]; then
  exec nejen-live-session
fi
