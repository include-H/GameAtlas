#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

append_godebug_flag() {
  local current="${GODEBUG:-}"
  local flag="goindex=0"

  case ",$current," in
    *",$flag,"*)
      printf '%s' "$current"
      ;;
    ",," )
      printf '%s' "$flag"
      ;;
    * )
      printf '%s,%s' "$current" "$flag"
      ;;
  esac
}

export GODEBUG="$(append_godebug_flag)"

cd "$SCRIPT_DIR"

echo "运行后端测试..."
go test ./...

echo "运行后端 vet..."
go vet ./...

echo "运行后端 deadcode 检查..."
export PATH="$(go env GOPATH)/bin:$PATH"
if ! command -v deadcode >/dev/null 2>&1; then
    echo "未安装 deadcode，自动安装（golang.org/x/tools/cmd/deadcode@v0.47.0）..."
    go install golang.org/x/tools/cmd/deadcode@v0.47.0
fi
if command -v deadcode >/dev/null 2>&1; then
    deadcode_output="$(deadcode ./...)"
    if [ -n "$deadcode_output" ]; then
        printf '%s\n' "$deadcode_output"
        echo "错误：发现不可达代码（deadcode）" >&2
        exit 1
    fi
else
    echo "警告：deadcode 不可用，已跳过（go install golang.org/x/tools/cmd/deadcode@v0.47.0）"
fi
