#!/usr/bin/env bash
# Baut ein (unsigniertes) Tizen-Widget-Paket vogelhaus-tv.wgt aus tv-app/.
# Zum Installieren auf einem Samsung-Fernseher muss das Paket mit einem
# Samsung-Zertifikat signiert werden (Tizen Studio / tizen CLI, siehe README.md).
# Braucht nur Python 3 (kein zip-Programm notwendig).
set -euo pipefail
cd "$(dirname "$0")"
AUS="./vogelhaus-tv.wgt"
rm -f "$AUS"
python3 - "$AUS" <<'PY'
import os
import sys
import zipfile

aus = sys.argv[1]
with zipfile.ZipFile(aus, "w", zipfile.ZIP_DEFLATED) as z:
    for name in ("config.xml", "index.html", "icon.png"):
        z.write(name, name)
    for ordner in ("css", "js"):
        for wurzel, _, dateien in os.walk(ordner):
            for d in sorted(dateien):
                if d == ".DS_Store":
                    continue
                pfad = os.path.join(wurzel, d)
                z.write(pfad, pfad)
print("Gebaut:", os.path.abspath(aus))
with zipfile.ZipFile(aus) as z:
    for i in z.infolist():
        print(f"{i.file_size:8d}  {i.filename}")
PY
