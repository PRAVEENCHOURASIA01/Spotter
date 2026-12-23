# Makes out/Upload-to-Store.msix, the file to upload to the Microsoft Store. Microsoft signs it there.
$ErrorActionPreference = 'Stop'
$folder = Join-Path $env:RUNNER_TEMP 'store'
New-Item -ItemType Directory -Force "$folder/Assets" | Out-Null
Copy-Item build/bin/Spotter.exe $folder
go build -trimpath -ldflags '-s -w -H windowsgui' -o "$folder/SpotterSignIn.exe" ./signin
if ($LASTEXITCODE) { throw 'SpotterSignIn.exe was not built' }

# The Store doesn't accept versions that start with 0, so 0.5.0 becomes 1.5.0.
$major, $minor, $patch = (Get-Content wails.json -Raw | ConvertFrom-Json).info.productVersion.Split('.')
$manifest = [xml](Get-Content build/windows/store/AppxManifest.xml -Raw)
$manifest.Package.Identity.Version = "$(1 + $major).$minor.$patch.0"
$manifest.Save("$folder/AppxManifest.xml")

Add-Type -AssemblyName System.Drawing
$icon = [System.Drawing.Image]::FromFile((Resolve-Path build/appicon.png))
function Save-Icon($size, $name) {
  $image = New-Object System.Drawing.Bitmap $size, $size
  $canvas = [System.Drawing.Graphics]::FromImage($image)
  $canvas.InterpolationMode = 'HighQualityBicubic'
  $canvas.PixelOffsetMode = 'HighQuality'
  $canvas.DrawImage($icon, 0, 0, $size, $size)
  $canvas.Dispose()
  $image.Save("$folder/Assets/$name.png")
  $image.Dispose()
}
Save-Icon 50 StoreLogo
Save-Icon 150 Square150x150Logo
Save-Icon 300 Square150x150Logo.scale-200
Save-Icon 44 Square44x44Logo
Save-Icon 88 Square44x44Logo.scale-200
foreach ($size in 16, 24, 32, 48, 256) {
  Save-Icon $size "Square44x44Logo.targetsize-$size"
  Save-Icon $size "Square44x44Logo.targetsize-${size}_altform-unplated"
}

$tools = Split-Path (Get-ChildItem 'C:/Program Files (x86)/Windows Kits/10/bin/10.*/x64/makeappx.exe' | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1)
& "$tools/makepri.exe" createconfig /cf "$env:RUNNER_TEMP/priconfig.xml" /dq en-US /o
if ($LASTEXITCODE) { throw 'makepri createconfig failed' }
# Without this, the sharper icons would end up in a separate file that isn't used.
$config = [xml](Get-Content "$env:RUNNER_TEMP/priconfig.xml" -Raw)
$config.resources.RemoveChild($config.resources.SelectSingleNode('packaging')) | Out-Null
$config.Save("$env:RUNNER_TEMP/priconfig.xml")
& "$tools/makepri.exe" new /pr $folder /cf "$env:RUNNER_TEMP/priconfig.xml" /of "$folder/resources.pri" /o
if ($LASTEXITCODE) { throw 'makepri new failed' }
& "$tools/makeappx.exe" pack /d $folder /p out/Upload-to-Store.msix /o
if ($LASTEXITCODE) { throw 'makeappx failed' }
"TOOLS=$tools" >> $env:GITHUB_ENV
