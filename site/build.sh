#!/bin/sh
# Baut die Webseite nach _site/. Stil und Symbole kommen aus der App.
set -eu
cd "$(dirname "$0")/.."
rm -rf _site
mkdir _site
cp -R site/index.html site/img _site/
cp web/ds.css web/icons.svg web/icon.svg _site/
