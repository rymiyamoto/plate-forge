#!/bin/sh
# 渡された引数を記録し、URL の代わりに手元のアーカイブを -o の先に置く
echo "$*" >>"$FAKE_DIR/curl.log"
[ -z "$FAKE_CURL_FAIL" ] || exit 22
while [ "$1" != -o ]; do shift; done
cp "$FAKE_DIR/archive" "$2"
