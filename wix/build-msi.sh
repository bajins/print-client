if [ $# -eq 0 ]; then
  me=$(basename $0)
  echo "用法: $me <版本号>"
  exit 1
fi
export CLIENT_VERSION=$1
LDFLAGS="print-client/lib.BuildDate=$CLIENT_VERSION"
CLIENT_DIR=$GOPATH/src/print-client

arch=$(arch)
if [[ "$arch" == "i686" ]]; then
  wixarch="x86"
elif [[ "$arch" == "x86_64" ]]; then
  wixarch="x64"
fi

MSI_FILE="$CLIENT_DIR/wix/print-client-$CLIENT_VERSION-$arch.msi"

echo "正在运行 go get..."
go get -ldflags -X="$LDFLAGS" -v print-client/...
rc=$?
if [[ $rc != 0 ]]; then
  echo "go get 出错，错误码 $rc。退出。"
  exit $rc
fi

echo "正在运行 generate-dependencies.sh..."
$CLIENT_DIR/wix/generate-dependencies.sh
rc=$?
if [[ $rc != 0 ]]; then
  echo "generate-dependencies.sh 出错，错误码 $rc。退出。"
  exit $rc
fi

echo "正在运行 WIX candle.exe..."
"$WIX/bin/candle.exe" -arch $wixarch "$CLIENT_DIR/wix/print-client-$wixarch.wxs" \
  "$CLIENT_DIR/wix/dependencies.wxs"
rc=$?
if [[ $rc != 0 ]]; then
  echo "WIX candle.exe 出错，错误码 $rc。退出。"
  exit $rc
fi

echo "正在运行 WIX light.exe..."
"$WIX/bin/light.exe" -ext "$WIX/bin/WixUIExtension.dll" \
  "$CLIENT_DIR/wix/print-client.wixobj" "$CLIENT_DIR/wix/dependencies.wixobj" \
  -o "$MSI_FILE"
rc=$?
if [[ $rc != 0 ]]; then
  echo "WIX light.exe 出错，错误码 $rc。退出。"
  exit $rc
fi

rm $CLIENT_DIR/wix/dependencies.wxs

echo "成功生成 $MSI_FILE"
