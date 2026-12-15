param([string]$Wix="wix", [string]$Winres="go-winres")
$ErrorActionPreference="Stop"
Set-Location (Join-Path $PSScriptRoot "..")
$version="3.1.0"
New-Item -ItemType Directory -Force output | Out-Null
& $Winres make --arch amd64 --in packaging/resources.json --product-version $version --file-version $version
if($LASTEXITCODE){throw "Resource compilation failed"}
go test ./...
if($LASTEXITCODE){throw "Tests failed"}
go vet ./...
if($LASTEXITCODE){throw "Vet failed"}
go build -trimpath -buildvcs=false -ldflags "-s -w -H=windowsgui" -o output/Fly.exe .
if($LASTEXITCODE){throw "Build failed"}
& $Wix build packaging/Fly.wxs -arch x64 -d "Version=$version" -intermediateFolder output/obj -o output/Fly-Setup-x64.msi
if($LASTEXITCODE){throw "MSI build failed"}
Get-FileHash output/Fly.exe,output/Fly-Setup-x64.msi | ForEach-Object { $_.Hash.ToLowerInvariant()+"  "+(Split-Path $_.Path -Leaf) } | Set-Content output/SHA256SUMS.txt -Encoding ascii
