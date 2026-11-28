# Prepare the per-user client. The caller supplies the short-lived invitation after installation.
param([Parameter(Mandatory=$true)][Uri]$Station)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
if ([Console]::IsOutputRedirected) { [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false) }

function Test-Pet([string]$Exe) {
    return ((Test-Path -LiteralPath $Exe -PathType Leaf) -and
        (Test-Path -LiteralPath (Join-Path (Split-Path $Exe) 'resources/app.asar') -PathType Leaf))
}
function Test-ReleaseUri([Uri]$Uri) {
    if ($Uri.UserInfo -or ($Uri.Scheme -ne 'https' -and
        -not ($Uri.Scheme -eq 'http' -and $Uri.IsLoopback))) {
        throw 'Release URLs must use HTTPS or HTTP on localhost.'
    }
}

$parent = Join-Path $env:LOCALAPPDATA 'Programs'
$dest = Join-Path $parent 'BlueStarPet'
$exe = Join-Path $dest 'BlueStarPet.exe'
if (Test-Pet $exe) { return $exe }
$defaultNsisExe = Join-Path $parent 'blue-star-pet/BlueStarPet.exe'
if (Test-Pet $defaultNsisExe) { return $defaultNsisExe }
# Previous portable installations may already have registered their real location.
$handler = Get-Item -LiteralPath 'HKCU:\Software\Classes\bluestar-pet\shell\open\command' -ErrorAction SilentlyContinue
if ($handler -and $handler.GetValue('') -match '^"([^"]+[\\/]BlueStarPet\.exe)"') {
    $existing = $Matches[1]
    if (Test-Pet $existing) { return $existing }
}
if (Test-Pet $exe) { return $exe }
if (Test-Path -LiteralPath $dest) { throw "Incomplete BlueStarPet installation at $dest." }
$native = [Environment]::GetEnvironmentVariable('PROCESSOR_ARCHITECTURE', 'Machine')
if (-not $native) { $native = $env:PROCESSOR_ARCHITEW6432 }
if (-not $native) { $native = $env:PROCESSOR_ARCHITECTURE }
switch ($native) {
    'ARM64' { $target = 'win32-arm64' }
    'AMD64' { $target = 'win32-x64' }
    default { throw "No desktop pet release for $native." }
}

Test-ReleaseUri $Station
$manifest = Invoke-RestMethod -UseBasicParsing -Uri ([Uri]::new($Station, '/desktop-downloads.json'))
$setup = $manifest | Where-Object { $_.target -eq ($target + '-setup') } | Select-Object -First 1
$entry = $setup
if (-not $entry) { $entry = $manifest | Where-Object { $_.target -eq $target } | Select-Object -First 1 }
if (-not $entry) { throw "The observatory has no release for $target." }
$url = [Uri]::new($Station, $entry.url)
Test-ReleaseUri $url
$stage = Join-Path $parent ('.blue-star-pet-' + [Guid]::NewGuid())
[void][IO.Directory]::CreateDirectory($stage)
try {
    $format = [IO.Path]::GetExtension($url.AbsolutePath)
    if ($format -notin @('.zip', '.exe')) { throw "Unsupported Windows package: $format." }
    $archive = Join-Path $stage ('client' + $format)
    $checksumFile = Join-Path $stage 'checksum'
    Invoke-WebRequest -UseBasicParsing -Uri ($url.AbsoluteUri + '.sha256') -OutFile $checksumFile
    $checksum = [IO.File]::ReadAllText($checksumFile).Trim()
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $checksum) {
        throw 'Desktop pet package failed SHA-256 verification.'
    }
    if ($format -eq '.exe') {
        if (-not $url.IsLoopback -and (Get-AuthenticodeSignature -LiteralPath $archive).Status -ne 'Valid') {
            throw 'The desktop pet installer does not have a valid publisher signature.'
        }
        # NSIS consumes the rest of its command line after the final /D=, including spaces.
        $install = Start-Process -FilePath $archive -ArgumentList "/S /currentuser /D=$dest" -Wait -PassThru
        if ($install.ExitCode -ne 0 -or -not (Test-Pet $exe)) { throw 'The desktop pet installer did not finish.' }
        return $exe
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory($archive, $stage)
    $bundle = Join-Path $stage ('BlueStarPet-' + $target)
    if (-not (Test-Pet (Join-Path $bundle 'BlueStarPet.exe'))) { throw 'Desktop pet missing from release.' }
    try { [IO.Directory]::Move($bundle, $dest) }
    catch [IO.IOException] { if (-not (Test-Pet $exe)) { throw } }
    return $exe
}
finally { Remove-Item -LiteralPath $stage -Recurse -Force }
