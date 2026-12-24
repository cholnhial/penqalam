#!/usr/bin/env bash
# Builds the APK with the Android SDK's own tools: no Gradle, no libraries.
#
#   ./build.sh                         out/penqalam-kindle-unsigned.apk, for penqalam.com
#   KEYSTORE=… KEY_ALIAS=… KEYSTORE_PASS=… ./build.sh     signed: out/penqalam-kindle.apk
#   ./build.sh test                    out/penqalam-kindle-test.apk, for a server and a made-up
#                                      Amazon on this computer (see README.md)
set -euo pipefail
cd "$(dirname "$0")"
sdk=${ANDROID_HOME:-$HOME/Android/Sdk}; tools=$sdk/build-tools/35.0.0; android=$sdk/platforms/android-35/android.jar
read -r code name < version
server=https://penqalam.com fake=
rm -rf out; mkdir -p out/classes out/gen/com/penqalam/kindle
cp -r res out/res
if [ "${1:-}" = test ]; then
  server=http://localhost:${PENQALAM_PORT:-8092} fake=http://localhost:${FAKE_PORT:-8099}
  sed -i 's/cleartextTrafficPermitted="false"/cleartextTrafficPermitted="true"/' out/res/xml/network.xml
fi
cat > out/gen/com/penqalam/kindle/Config.java <<JAVA
package com.penqalam.kindle;
final class Config {
    static final String SERVER = "$server", FAKE_AMAZON = "$fake";
    static final int VERSION = $code;
}
JAVA
"$tools/aapt2" compile --dir out/res -o out/res.zip
"$tools/aapt2" link -o out/base.apk --manifest AndroidManifest.xml -I "$android" -A assets --java out/gen \
  --min-sdk-version 26 --target-sdk-version 35 --version-code "$code" --version-name "$name" out/res.zip
javac --release 17 -Xlint:all,-options,-deprecation,-serial -cp "$android" -d out/classes $(find src out/gen -name '*.java')
"$tools/d8" --release --min-api 26 --lib "$android" --output out $(find out/classes -name '*.class')
(cd out && zip -qj base.apk classes.dex)
"$tools/zipalign" -f 4 out/base.apk out/penqalam-kindle-unsigned.apk
if [ "${1:-}" = test ]; then
  [ -f test.keystore ] || keytool -genkeypair -keystore test.keystore -storepass testtest -alias test -keyalg RSA -keysize 2048 -validity 3650 -dname "CN=Test" 2>/dev/null
  "$tools/apksigner" sign --ks test.keystore --ks-pass pass:testtest --out out/penqalam-kindle-test.apk out/penqalam-kindle-unsigned.apk
elif [ -n "${KEYSTORE:-}" ]; then
  "$tools/apksigner" sign --ks "$KEYSTORE" --ks-key-alias "$KEY_ALIAS" --ks-pass env:KEYSTORE_PASS --out out/penqalam-kindle.apk out/penqalam-kindle-unsigned.apk
fi
ls -l out/*.apk | awk '{print $5, $NF}'
