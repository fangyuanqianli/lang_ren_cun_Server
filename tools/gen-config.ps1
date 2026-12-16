# 建筑数值配置同步：config/buildings.xlsx → 服务端 Go 常量 + 客户端 JSON
#
# 用法：改完 Excel（用 Excel 打开 config\buildings.xlsx）后，右键“使用 PowerShell 运行”，
#       或在仓库根目录执行：  powershell -ExecutionPolicy Bypass -File tools\gen-config.ps1
#
# 客户端路径不同的话改下面这一行（或临时传 -ClientJson）。
param(
    [string]$ClientJson = "D:\workspace_view\ghost-in-school_-client\config\buildings.json"
)

$ErrorActionPreference = "Stop"
$repo = Split-Path $PSScriptRoot -Parent
Set-Location $repo

Write-Host "读取配置表: $repo\config\buildings.xlsx"
go run ./cmd/configgen -json $ClientJson
if ($LASTEXITCODE -ne 0) {
    Write-Host "导出失败，请检查上面的报错（等级要从 1 连续、染色要 #RRGGBB）" -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "完成。服务端需重新构建： go build -o LangRenCun.exe ./cmd/server" -ForegroundColor Green
Write-Host "客户端 JSON 已更新，Godot 里重新运行场景即可生效" -ForegroundColor Green
