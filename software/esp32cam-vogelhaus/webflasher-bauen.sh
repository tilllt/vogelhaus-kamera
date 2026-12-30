#!/usr/bin/env bash
# Baut die Vogelhaus-Firmware (mit den Startwerten aus config.h.example) und
# legt die Teile fuer den Webflasher unter server/static/flasher/firmware/ ab.
# Voraussetzung: arduino-cli mit dem esp32-Paket (esp32:esp32:esp32cam).
set -euo pipefail

HIER="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HIER/../.." && pwd)"
ARDUINO_CLI="${ARDUINO_CLI:-arduino-cli}"
ZIEL="$REPO/server/static/flasher/firmware"
BAU="${BAU:-/tmp/vogelhaus-webflasher-build}"

rm -rf "$BAU"
mkdir -p "$BAU/esp32cam-vogelhaus"
cp "$HIER/esp32cam-vogelhaus.ino" "$BAU/esp32cam-vogelhaus/"
# Startwerte sind absichtlich die Beispielwerte (keine Geheimnisse im Abbild).
cp "$HIER/config.h.example" "$BAU/esp32cam-vogelhaus/config.h"

"$ARDUINO_CLI" compile --fqbn esp32:esp32:esp32cam \
  --build-path "$BAU/build" "$BAU/esp32cam-vogelhaus"

mkdir -p "$ZIEL"
cp "$BAU/build/esp32cam-vogelhaus.ino.bootloader.bin" "$ZIEL/bootloader.bin"
cp "$BAU/build/esp32cam-vogelhaus.ino.partitions.bin" "$ZIEL/partitions.bin"
cp "$BAU/build/boot_app0.bin"                       "$ZIEL/boot_app0.bin"
cp "$BAU/build/esp32cam-vogelhaus.ino.bin"          "$ZIEL/vogelhaus.bin"

echo "Firmware-Teile fuer den Webflasher:"
ls -l "$ZIEL"
