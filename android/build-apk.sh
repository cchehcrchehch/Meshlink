#!/bin/sh
# 手工构建 meshlink 独立 APK：javac + d8 + aapt2 + apksigner，链接 gomobile AAR。
set -eu

ROOT=$(cd "$(dirname "$0")" && pwd)
: "${ANDROID_SDK:=$HOME/android/sdk}"
: "${JAVA_HOME:=$HOME/android/jdkroot/usr/lib/jvm/java-17-openjdk}"

JDK_ROOT=$(cd "$JAVA_HOME/../.." && pwd)
export LD_LIBRARY_PATH="$JAVA_HOME/lib:$JAVA_HOME/lib/server:$JDK_ROOT/lib:$JDK_ROOT/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
JAVA="$JAVA_HOME/bin/java"
JAVAC="$JAVA_HOME/bin/javac"
KEYTOOL="$JAVA_HOME/bin/keytool"

APP="$ROOT/app/src/main"
OUT="$ROOT/build"
BT="$ANDROID_SDK/build-tools/35.0.0"
AAR="$ROOT/app/libs/meshlink.aar"
AJAR=$(ls "$ANDROID_SDK"/platforms/android-*/android.jar | sort | tail -1)
[ -f "$AJAR" ] || { echo "缺少 android.jar"; exit 1; }
[ -f "$AAR" ] || { echo "缺少 app/libs/meshlink.aar（先运行 gomobile bind）"; exit 1; }
[ -x "$BT/aapt2" ] || { echo "缺少 build-tools"; exit 1; }

rm -rf "$OUT/classes" "$OUT/dex" "$OUT/compiled" "$OUT/gen" "$OUT/aar" \
	"$OUT"/base.apk "$OUT"/withdex.apk "$OUT"/aligned.apk
mkdir -p "$OUT/classes" "$OUT/dex" "$OUT/compiled" "$OUT/gen" "$OUT/aar" "$OUT/keys"
unzip -q "$AAR" -d "$OUT/aar"
AAR_CLASSES="$OUT/aar/classes.jar"

echo "== aapt2 =="
"$BT/aapt2" compile --dir "$APP/res" -o "$OUT/compiled"
"$BT/aapt2" link -o "$OUT/base.apk" -I "$AJAR" \
	--manifest "$APP/AndroidManifest.xml" \
	--java "$OUT/gen" \
	--min-sdk-version 24 --target-sdk-version 34 --version-code 2 --version-name 0.2.0 \
	"$OUT"/compiled/*.flat

echo "== javac =="
"$JAVAC" --release 17 -classpath "$AJAR:$AAR_CLASSES" -d "$OUT/classes" \
	$(find "$APP/java" "$OUT/gen" -name '*.java')

echo "== d8 =="
"$JAVA" -cp "$BT/lib/d8.jar" com.android.tools.r8.D8 --min-api 24 --lib "$AJAR" \
	--output "$OUT/dex" $(find "$OUT/classes" -name '*.class') "$AAR_CLASSES"

echo "== 打包 =="
ZIPADD="$OUT/zipadd"
(cd "$ROOT/.." && go build -o "$ZIPADD" ./tools/zipadd)
"$ZIPADD" "$OUT/base.apk" "$OUT/withdex.apk" "$OUT/dex/classes.dex"
for so in $(find "$OUT/aar/jni" -name '*.so'); do
	abi=$(basename "$(dirname "$so")")
	"$ZIPADD" "$OUT/withdex.apk" "$OUT/withlib.apk" "$so" "lib/$abi/$(basename "$so")"
	mv "$OUT/withlib.apk" "$OUT/withdex.apk"
done

echo "== 签名 =="
"$BT/zipalign" -f 4 "$OUT/withdex.apk" "$OUT/aligned.apk"
if [ ! -f "$OUT/keys/debug.keystore" ]; then
	"$KEYTOOL" -genkeypair -keystore "$OUT/keys/debug.keystore" -storepass android \
		-keypass android -alias androiddebugkey -keyalg RSA -keysize 2048 \
		-validity 10000 -dname "CN=Android Debug,O=Android,C=US" >/dev/null 2>&1
fi
"$JAVA" -jar "$BT/lib/apksigner.jar" sign \
	--ks "$OUT/keys/debug.keystore" --ks-pass pass:android --key-pass pass:android \
	--ks-key-alias androiddebugkey --out "$OUT/meshlink-0.2.0-debug.apk" "$OUT/aligned.apk"
"$JAVA" -jar "$BT/lib/apksigner.jar" verify --verbose "$OUT/meshlink-0.2.0-debug.apk" | head -3
echo "APK: $OUT/meshlink-0.2.0-debug.apk"
