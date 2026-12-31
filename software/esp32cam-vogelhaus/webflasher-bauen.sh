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

# min_spiffs: zwei gleich grosse App-Speicherplaetze (ota_0/ota_1) - noetig fuer OTA.
"$ARDUINO_CLI" compile --fqbn "esp32:esp32:esp32cam:PartitionScheme=min_spiffs" \
  --build-path "$BAU/build" "$BAU/esp32cam-vogelhaus"

mkdir -p "$ZIEL"
cp "$BAU/build/esp32cam-vogelhaus.ino.bootloader.bin" "$ZIEL/bootloader.bin"
cp "$BAU/build/esp32cam-vogelhaus.ino.partitions.bin" "$ZIEL/partitions.bin"
cp "$BAU/build/boot_app0.bin"                       "$ZIEL/boot_app0.bin"
cp "$BAU/build/esp32cam-vogelhaus.ino.bin"          "$ZIEL/vogelhaus.bin"

# Auskunft fuer OTA: Version steht im Sketch, Groesse und SHA-256 kommen vom Abbild.
VERSION="$(sed -n 's/^#define FIRMWARE_VERSION "\([^"]*\)".*/\1/p' "$HIER/esp32cam-vogelhaus.ino" | head -1)"
if [ -z "$VERSION" ]; then echo "FIRMWARE_VERSION fehlt im Sketch" >&2; exit 1; fi
SHA="$(sha256sum "$ZIEL/vogelhaus.bin" | cut -d' ' -f1)"
SIZE="$(stat -c %s "$ZIEL/vogelhaus.bin")"
printf '{"version":"%s","file":"vogelhaus.bin","sha256":"%s","size":%s}\n' "$VERSION" "$SHA" "$SIZE" > "$ZIEL/latest.json"
# Die Webflasher-Seite zeigt die Version aus manifest.json - dieselbe wie im Sketch.
sed -i -E "s/(\"version\"[[:space:]]*:[[:space:]]*\")[^\"]*(\")/\1${VERSION}\2/" "$REPO/server/static/flasher/manifest.json"

echo "Firmware-Version $VERSION, $SIZE Bytes, SHA-256 $SHA"
echo "Firmware-Teile fuer den Webflasher:"
ls -l "$ZIEL"
