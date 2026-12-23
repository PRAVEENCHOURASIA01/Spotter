# Installs the Store package on this computer and uses it like a person would. Only for a computer that is thrown away afterwards.
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'This changes the real Downloads folder, so it only runs on the build computer.' }
$temp = $env:RUNNER_TEMP
$folder = "$temp/store"

function Wait-For($what, [scriptblock]$done, $seconds = 60) {
  for ($i = 0; $i -lt $seconds * 2; $i++) { if (& $done) { "ok: $what"; return }; Start-Sleep -Milliseconds 500 }
  Get-Process Spotter* | Format-Table Id, MainWindowTitle, Path | Out-String | Write-Host
  throw "gave up waiting for: $what"
}

# The Store signs the real package. Here a certificate that only this computer trusts takes its place.
$publisher = ([xml](Get-Content "$folder/AppxManifest.xml" -Raw)).Package.Identity.Publisher
$certificate = New-SelfSignedCertificate -Type Custom -Subject $publisher -KeyUsage DigitalSignature -FriendlyName test -CertStoreLocation Cert:\CurrentUser\My -TextExtension '2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}'
Export-Certificate -Cert $certificate -FilePath "$temp/test.cer" | Out-Null
Import-Certificate -FilePath "$temp/test.cer" -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
function Install-Signed($package) {
  & "$env:TOOLS/signtool.exe" sign /fd SHA256 /sha1 $certificate.Thumbprint $package
  if ($LASTEXITCODE) { throw 'signing failed' }
  Add-AppxPackage $package -ForceApplicationShutdown
}

# Settings left by the version from the website. The Store version should carry on with them.
$downloads = (New-Object -ComObject Shell.Application).NameSpace('shell:Downloads').Self.Path
$documents = [Environment]::GetFolderPath('MyDocuments')
New-Item -ItemType Directory -Force "$env:APPDATA/Tidy Downloads", $downloads, $documents | Out-Null
@{ rules = @{ pdf = $documents }; wait = 0; background = $true } | ConvertTo-Json | Set-Content "$env:APPDATA/Tidy Downloads/settings.json"

Copy-Item out/Upload-to-Store.msix "$temp/first.msix"
Install-Signed "$temp/first.msix"
$app = Get-AppxPackage | Where-Object InstallLocation -Like '*Spotter*'
$family = $app.PackageFamilyName
$task = "HKCU:\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData\$family\SpotterSignIn"
function Open-App { Start-Process "shell:AppsFolder\$family!Spotter" }
function Get-Window { Get-Process Spotter -ErrorAction Ignore | Where-Object MainWindowTitle -EQ 'Spotter' }
function Get-Helper { Get-Process Spotter -ErrorAction Ignore | Where-Object MainWindowTitle -NE 'Spotter' }
function Start-SignIn { Invoke-CommandInDesktopPackage -PackageFamilyName $family -AppId Spotter -Command "$((Get-AppxPackage $app.Name).InstallLocation)\SpotterSignIn.exe" }
function Test-Move($name) {
  Set-Content "$downloads/$name.pdf" $name
  Wait-For "$name.pdf moved by itself" { (Test-Path "$documents/$name.pdf") -and -not (Test-Path "$downloads/$name.pdf") }
}

Open-App
Wait-For 'the window' { Get-Window }
Wait-For 'the background helper' { @(Get-Process Spotter).Count -ge 2 }
Wait-For 'starting at sign-in to be on' { (Get-ItemProperty $task -ErrorAction Ignore).State -eq 2 }
Start-Sleep 8
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$area = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$image = New-Object System.Drawing.Bitmap $area.Width, $area.Height
[System.Drawing.Graphics]::FromImage($image).CopyFromScreen($area.Location, [System.Drawing.Point]::Empty, $area.Size)
$image.Save((Join-Path $pwd 'store.png'))

(Get-Window).CloseMainWindow() | Out-Null
Wait-For 'the window to close' { -not (Get-Window) }
Test-Move 'after-closing'

Get-Helper | Stop-Process -Force
Wait-For 'the helper to stop' { -not (Get-Process Spotter -ErrorAction Ignore) }
Start-SignIn
Test-Move 'after-sign-in'

# An update gets a new folder, and the next sign-in comes before the app is opened again.
$manifest = [xml](Get-Content "$folder/AppxManifest.xml" -Raw)
$version = [version]$manifest.Package.Identity.Version
$manifest.Package.Identity.Version = "$($version.Major).$($version.Minor).$($version.Build + 1).0"
$manifest.Save("$folder/AppxManifest.xml")
& "$env:TOOLS/makeappx.exe" pack /d $folder /p "$temp/second.msix" /o | Out-Null
Install-Signed "$temp/second.msix"
Wait-For 'the update' { (Get-AppxPackage $app.Name).Version -ne $app.Version }
Get-Process Spotter -ErrorAction Ignore | Stop-Process -Force
Start-SignIn
Test-Move 'after-update'
if ((Get-ItemProperty $task).State -ne 2) { throw 'the update switched off starting at sign-in' }

$settings = "$env:LOCALAPPDATA/Packages/$family/LocalCache/Roaming/Tidy Downloads/settings.json", "$env:APPDATA/Tidy Downloads/settings.json" | Where-Object { Test-Path $_ } | Select-Object -First 1
$saved = Get-Content $settings -Raw | ConvertFrom-Json
$saved.background = $false
$saved | ConvertTo-Json -Depth 9 | Set-Content $settings
Open-App
Wait-For 'the window again' { Get-Window }
Wait-For 'starting at sign-in to be off' { (Get-ItemProperty $task).State -eq 0 }
Wait-For 'the helper to leave' { -not (Get-Helper) }

Get-Process Spotter | Stop-Process -Force
Remove-AppxPackage (Get-AppxPackage $app.Name).PackageFullName
Wait-For 'the app to be gone' { -not (Get-AppxPackage $app.Name) }
