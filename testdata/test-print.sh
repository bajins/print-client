#!/usr/bin/env bash
# 本地打印测试脚本：通过 Privet HTTP API 提交文档到 print-client。
# 用法:
#   PORT=26001 ./test-print.sh                          # 默认 testdata/test.pdf
#   PORT=26001 ./test-print.sh testdata/test.txt        # 提交纯文本
#   PORT=26001 ./test-print.sh /path/to/photo.png       # 提交图片
# PORT 从 print-client 启动日志或 netstat 获取（每台打印机各占一个 26000-26999 端口）。
# Content-Type 根据文件扩展名自动推断。
set -e
PORT="${PORT:-26001}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BASE="http://127.0.0.1:$PORT"

# 根据文件扩展名推断 Content-Type
# 参数:
#   $1 - 文件路径
# 返回:
#   对应的 MIME 类型字符串，未知扩展名返回 application/octet-stream
function detect_content_type() {
  local ext
  ext="${1##*.}"
  ext="${ext,,}"  # 转小写
  case "$ext" in
    pdf)  echo "application/pdf" ;;
    ps)   echo "application/postscript" ;;
    txt)  echo "text/plain" ;;
    png)  echo "image/png" ;;
    jpg|jpeg) echo "image/jpeg" ;;
    gif)  echo "image/gif" ;;
    emf)  echo "image/emf" ;;
    *)    echo "application/octet-stream" ;;
  esac
}

# 读取文件参数，未指定时默认 test.pdf
DOC_FILE="${1:-$SCRIPT_DIR/test.pdf}"

# 将相对路径转为基于调用目录的绝对路径，使 curl 能正确找到文件
if [[ ! "$DOC_FILE" =~ ^/ && ! "$DOC_FILE" =~ ^[A-Za-z]: ]]; then
  DOC_FILE="$PWD/$DOC_FILE"
fi

if [ ! -f "$DOC_FILE" ]; then
  echo "错误: 文件不存在: $DOC_FILE" >&2
  exit 1
fi

DOC_TYPE=$(detect_content_type "$DOC_FILE")

echo ">>> /privet/info (获取 X-Privet-Token)"
# /privet/info 仅校验 X-Privet-Token header 是否存在（任意值即可），
# 响应 body 中的 x-privet-token 字段为后续接口需携带的有效 token。
INFO=$(curl -s -H "X-Privet-Token: x" "$BASE/privet/info")
echo "$INFO" | head -6
TOKEN=$(echo "$INFO" | grep -o '"x-privet-token": *"[^"]*"' | sed 's/.*: *"\([^"]*\)".*/\1/')
echo "token=$TOKEN"

echo ">>> /privet/capabilities (获取打印机能力描述)"
# /privet/capabilities 返回 CDD (Cloud Device Description) 格式的打印机能力，
# 包括支持的介质尺寸、颜色模式、分辨率、双面打印等选项。
CAPABILITIES=$(curl -s -H "X-Privet-Token: $TOKEN" "$BASE/privet/capabilities")
echo "$CAPABILITIES" | head -20

echo ">>> /privet/printer/createjob"
RESP=$(curl -s -X POST -H "X-Privet-Token: $TOKEN" -H "Content-Type: application/json" \
  -d '{"version":"1.0","print":{}}' "$BASE/privet/printer/createjob")
echo "$RESP"
JOB_ID=$(echo "$RESP" | grep -o '"job_id": *"[^"]*"' | sed 's/.*: *"\([^"]*\)".*/\1/')
echo "job_id=$JOB_ID"

echo ">>> /privet/printer/submitdoc ($DOC_FILE, Content-Type: $DOC_TYPE)"
if [ "$DOC_TYPE" = "application/pdf" ]; then
  echo "    （虚拟打印机会弹保存对话框，请选择路径完成打印）"
fi
curl -s -X POST -H "X-Privet-Token: $TOKEN" -H "Content-Type: $DOC_TYPE" \
  --data-binary @"$DOC_FILE" "$BASE/privet/printer/submitdoc?job_id=$JOB_ID&job_name=test&user_name=test"; echo

echo ">>> /privet/printer/jobstate"
curl -s -H "X-Privet-Token: $TOKEN" "$BASE/privet/printer/jobstate?job_id=$JOB_ID"; echo
