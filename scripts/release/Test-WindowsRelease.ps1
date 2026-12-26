#requires -Version 5.1
<#
.SYNOPSIS
Verifies a built MagicHandy Windows payload and its install lifecycle.

.DESCRIPTION
Portable payload and checksum checks are always read-only. -ExerciseInstaller
uses an isolated current-user install directory. -ExerciseDefaultInstall also
tests the real Program Files default and clean user-data removal, but refuses to
run when an existing packaged install or default MagicHandy data directory is
present. ArtifactPolicy separates unsigned CI, portable-only, reviewed unsigned
public, and future Authenticode-signed setup releases.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $true)][string]$Commit,
    [string]$ArtifactsRoot = '',
    [string]$RepositoryRoot = '',
    [ValidateSet('clean', 'dirty', 'unverified')][string]$ExpectedSourceState = 'clean',
    [ValidateSet('UnsignedCI', 'PortablePublic', 'ReviewedUnsignedPublic', 'SignedPublic')][string]$ArtifactPolicy = 'UnsignedCI',
    [string]$ReviewedFalsePositiveCaseID = '',
    [string]$ExpectedSignerThumbprint = '',
    [switch]$ExerciseInstaller,
    [switch]$ExerciseDefaultInstall
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ([string]::IsNullOrWhiteSpace($RepositoryRoot)) {
    $RepositoryRoot = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
} else {
    $RepositoryRoot = [System.IO.Path]::GetFullPath($RepositoryRoot)
}
if ([string]::IsNullOrWhiteSpace($ArtifactsRoot)) {
    $ArtifactsRoot = Join-Path $RepositoryRoot 'artifacts'
}
$ArtifactsRoot = [System.IO.Path]::GetFullPath($ArtifactsRoot)
$Commit = $Commit.Trim().ToLowerInvariant()
$artifactVersion = $Version -replace '[^0-9A-Za-z._-]', '-'
$appID = '{A9859C5A-AD69-4D2E-91DA-809D109984DA}_is1'

if ($ExerciseDefaultInstall -and -not $ExerciseInstaller) {
    throw '-ExerciseDefaultInstall requires -ExerciseInstaller.'
}
if ($ArtifactPolicy -eq 'PortablePublic' -and ($ExerciseInstaller -or $ExerciseDefaultInstall)) {
    throw 'PortablePublic artifacts intentionally contain no setup executable and cannot exercise installer lifecycle tests.'
}
$reviewedCaseID = '15c1e36d-fb35-4c5d-85de-83707169818a'
$reviewedVersions = @('0.1.0-alpha.8', '0.1.0-alpha.9', '0.1.0-alpha.10', '0.1.0-alpha.11', '0.1.0-alpha.13', '0.1.0-alpha.14', '0.1.0-alpha.15', '0.1.0-alpha.16', '0.1.0-alpha.17', '0.1.0-alpha.18', '0.1.0-alpha.19', '0.1.0-alpha.20', '0.1.0-alpha.21', '0.1.0-alpha.22', '0.1.0-alpha.23', '0.1.0-alpha.24', '0.1.0-alpha.25', '0.1.0-alpha.26', '0.1.0-alpha.27', '0.1.0-alpha.28', '0.1.0-alpha.29', '0.1.0-alpha.30', '0.1.0-alpha.31', '0.1.0-alpha.32', '0.1.0-alpha.33', '0.1.0-alpha.34', '0.1.0-alpha.35', '0.1.0-alpha.36', '0.1.0-alpha.37', '0.1.0-alpha.38', '0.1.0-alpha.39', '0.1.0-alpha.40', '0.1.0-alpha.41', '0.1.0-alpha.42', '0.1.0-alpha.43', '0.1.0-alpha.44', '0.1.0-alpha.45', '0.1.0-alpha.46', '0.1.0-alpha.47', '0.1.0-alpha.48', '0.1.0-alpha.49', '0.1.0-alpha.50', '0.1.0-alpha.51', '0.1.0-alpha.52', '0.1.0-alpha.53', '0.1.0-alpha.54', '0.1.0-alpha.55', '0.1.0-alpha.56', '0.1.0-alpha.57', '0.1.0-alpha.58', '0.1.0-alpha.59', '0.1.0-alpha.60', '0.1.0-alpha.61', '0.1.0-alpha.62', '0.1.0-alpha.63', '0.1.0-alpha.64', '0.1.0-alpha.66', '0.1.0-alpha.67', '0.1.0-alpha.68', '0.1.0-alpha.69', '0.1.0-alpha.70', '0.1.0-alpha.71', '0.1.0-alpha.72', '0.1.0-alpha.73', '0.1.0-alpha.74', '0.1.0-alpha.75', '0.1.0-alpha.76', '0.1.0-alpha.77', '0.1.0-alpha.78', '0.1.0-alpha.79', '0.1.0-alpha.80', '0.1.0-alpha.81', '0.1.0-alpha.82', '0.1.0-alpha.83', '0.1.0-alpha.84', '0.1.0-alpha.85', '0.1.0-alpha.86', '0.1.0-alpha.87', '0.1.0-alpha.88', '0.1.0-alpha.89', '0.1.0-alpha.90', '0.1.0-alpha.91', '0.1.0-alpha.92', '0.1.0-alpha.93', '0.1.0-alpha.94', '1.0.0', '1.1.0', '1.2.0', '1.3.0', '1.3.1', '1.3.2', '1.4.0', '1.5.0')
if ($ArtifactPolicy -eq 'ReviewedUnsignedPublic') {
    if ($ReviewedFalsePositiveCaseID.Trim().ToLowerInvariant() -ne $reviewedCaseID) {
        throw "ReviewedUnsignedPublic requires Microsoft false-positive case $reviewedCaseID."
    }
    if ($Version.Trim() -notin $reviewedVersions) {
        throw "ReviewedUnsignedPublic is approved only for versions $($reviewedVersions -join ', ')."
    }
} elseif (-not [string]::IsNullOrWhiteSpace($ReviewedFalsePositiveCaseID)) {
    throw '-ReviewedFalsePositiveCaseID is valid only with ReviewedUnsignedPublic.'
}
$normalizedSignerThumbprint = $ExpectedSignerThumbprint.Replace(' ', '').Trim().ToUpperInvariant()
if ($ArtifactPolicy -eq 'SignedPublic' -and $normalizedSignerThumbprint -notmatch '^[0-9A-F]{40}$') {
    throw 'SignedPublic requires -ExpectedSignerThumbprint with the approved 40-character certificate thumbprint.'
}

function Assert-Release {
    param(
        [Parameter(Mandatory = $true)][bool]$Condition,
        [Parameter(Mandatory = $true)][string]$Message
    )
    if (-not $Condition) {
        throw "Release acceptance failed: $Message"
    }
}

function Invoke-ReleaseProcess {
    param(
        [Parameter(Mandatory = $true)][string]$FilePath,
        [Parameter(Mandatory = $true)][string[]]$ArgumentList,
        [Parameter(Mandatory = $true)][string]$Description
    )
    $process = Start-Process -FilePath $FilePath -ArgumentList $ArgumentList -Wait -PassThru
    if ($process.ExitCode -ne 0) {
        throw "$Description failed with exit $($process.ExitCode)."
    }
}

function Assert-Version {
    param([Parameter(Mandatory = $true)][string]$Executable)
    $reported = @(& $Executable -version 2>&1) -join "`n"
    if ($LASTEXITCODE -ne 0) {
        throw "Version probe failed for '$Executable'."
    }
    $expected = "magichandy $Version ($Commit)"
    Assert-Release -Condition ($reported.Trim() -eq $expected) -Message "version output '$($reported.Trim())' should equal '$expected'"
}

function Get-PEMachine {
    param([Parameter(Mandatory = $true)][string]$Path)

    $stream = [System.IO.File]::OpenRead($Path)
    $reader = [System.IO.BinaryReader]::new($stream)
    try {
        if ($reader.ReadUInt16() -ne 0x5a4d) {
            throw "'$Path' does not have a DOS executable header."
        }
        $stream.Position = 0x3c
        $peOffset = $reader.ReadUInt32()
        if ($peOffset -gt ($stream.Length - 6)) {
            throw "'$Path' has an invalid PE header offset."
        }
        $stream.Position = $peOffset
        if ($reader.ReadUInt32() -ne 0x00004550) {
            throw "'$Path' does not have a PE signature."
        }
        return $reader.ReadUInt16()
    } finally {
        $reader.Dispose()
    }
}

function Assert-AuthenticodeStatus {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][System.Management.Automation.SignatureStatus]$ExpectedStatus,
        [Parameter(Mandatory = $true)][string]$Description,
        [string]$SignerThumbprint = ''
    )
    $signature = Get-AuthenticodeSignature -LiteralPath $Path
    Assert-Release -Condition ($signature.Status -eq $ExpectedStatus) -Message "$Description Authenticode status should be $ExpectedStatus, got $($signature.Status)"
    if ($ExpectedStatus -eq [System.Management.Automation.SignatureStatus]::Valid) {
        Assert-Release -Condition ($null -ne $signature.SignerCertificate) -Message "$Description should expose a signer certificate"
        $actualThumbprint = $signature.SignerCertificate.Thumbprint.Replace(' ', '').Trim().ToUpperInvariant()
        Assert-Release -Condition ($actualThumbprint -eq $SignerThumbprint) -Message "$Description signer thumbprint should match the approved release identity"
        Assert-Release -Condition ($signature.SignerCertificate.Subject -ne $signature.SignerCertificate.Issuer) -Message "$Description must not use a self-signed certificate"
        Assert-Release -Condition ($null -ne $signature.TimeStamperCertificate) -Message "$Description should carry a trusted timestamp"
        Assert-Release -Condition (-not [string]::IsNullOrWhiteSpace([string]$signature.TimeStamperCertificate.Subject)) -Message "$Description should carry a trusted timestamp"
    }
}

function Wait-MagicHandyReady {
    param([Parameter(Mandatory = $true)][int]$Port, [Parameter(Mandatory = $true)][Diagnostics.Process]$Process)
    for ($attempt = 0; $attempt -lt 100; $attempt++) {
        $Process.Refresh()
        if ($Process.HasExited) {
            $Process.WaitForExit()
            break
        }
        try {
            $main = Invoke-RestMethod -Uri "http://127.0.0.1:$Port/healthz" -TimeoutSec 1
            $remote = Invoke-RestMethod -Uri "http://127.0.0.1:$($Port + 1)/healthz" -TimeoutSec 1
            if ($main.status -eq 'ok' -and $remote.status -eq 'ok') { return }
        } catch {
            Start-Sleep -Milliseconds 125
        }
    }
    $reason = if ($Process.HasExited) { "exited with code $($Process.ExitCode)" } else { 'did not become ready' }
    $details = @()
    foreach ($path in @($Process.StartupStdout, $Process.StartupStderr)) {
        if (Test-Path -LiteralPath $path) { $details += @(Get-Content -LiteralPath $path -Tail 60) }
    }
    throw "MagicHandy $reason on ports $Port/$($Port + 1). Startup logs: $($Process.StartupStderr)`n$($details -join "`n")"
}

function Get-AvailableLoopbackPort {
    # The app binds both its main and adjacent remote socket before healthz.
    # A free main port alone does not establish that the app can start.
    # Avoid the usual outbound ephemeral range: a released adjacent port can
    # otherwise be claimed by network traffic before the fixed-port launch.
    for ($attempt = 0; $attempt -lt 128; $attempt++) {
        $port = Get-Random -Minimum 20000 -Maximum 40000
        $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, $port)
        $remote = $null
        try {
            $listener.ExclusiveAddressUse = $true
            try { $listener.Start() } catch [Net.Sockets.SocketException] { continue }
            $remote = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, $port + 1)
            $remote.ExclusiveAddressUse = $true
            try { $remote.Start() } catch [Net.Sockets.SocketException] { continue }
            return $port
        } finally {
            if ($null -ne $remote) { $remote.Stop() }
            $listener.Stop()
        }
    }
    throw 'Could not find available main and remote ports for release acceptance.'
}

function Start-ReleaseTestApp {
    param(
        [Parameter(Mandatory = $true)][string]$Executable,
        [Parameter(Mandatory = $true)][int]$Port,
        [Parameter(Mandatory = $true)][string]$LogDirectory,
        [Parameter(Mandatory = $true)][string]$Stage,
        [string]$DataDirectory = ''
    )
    New-Item -ItemType Directory -Force -Path $LogDirectory | Out-Null
    $stdoutPath = Join-Path $LogDirectory "$Stage.stdout.log"
    $stderrPath = Join-Path $LogDirectory "$Stage.stderr.log"
    $arguments = @('-addr', "127.0.0.1:$Port", '-console', 'plain')
    if ($DataDirectory) { $arguments += @('-data-dir', ('"{0}"' -f $DataDirectory)) }
    $process = Start-Process -FilePath $Executable -ArgumentList $arguments -PassThru -WindowStyle Hidden `
        -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath
    $process | Add-Member -NotePropertyName StartupStdout -NotePropertyValue $stdoutPath
    $process | Add-Member -NotePropertyName StartupStderr -NotePropertyValue $stderrPath
    return $process
}

function Get-Uninstaller {
    param([Parameter(Mandatory = $true)][string]$InstallDirectory)
    $uninstallers = @(Get-ChildItem -LiteralPath $InstallDirectory -Filter 'unins*.exe' -File)
    Assert-Release -Condition ($uninstallers.Count -eq 1) -Message "one uninstaller should exist in '$InstallDirectory'"
    return $uninstallers[0].FullName
}

function Assert-UninstallEntry {
    param(
        [Parameter(Mandatory = $true)][string]$RegistryPath,
        [Parameter(Mandatory = $true)][string]$InstallDirectory
    )
    Assert-Release -Condition (Test-Path -LiteralPath $RegistryPath) -Message "Add/Remove Programs entry '$RegistryPath' should exist"
    $entry = Get-ItemProperty -LiteralPath $RegistryPath
    $displayName = [string]$entry.DisplayName
    $allowedDisplayNames = @('MagicHandy')
    $machineEntry = "HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$appID"
    if ($RegistryPath.StartsWith('HKCU:\', [StringComparison]::OrdinalIgnoreCase) -and (Test-Path -LiteralPath $machineEntry)) {
        # Inno Setup disambiguates a per-user install from an existing machine-wide
        # install so Windows does not show two identically named entries.
        $allowedDisplayNames += 'MagicHandy (Current user)'
    }
    Assert-Release -Condition ($displayName -in $allowedDisplayNames) -Message "Add/Remove Programs display name '$displayName' should be one of: $($allowedDisplayNames -join ', ')"
    Assert-Release -Condition ([string]$entry.DisplayVersion -eq $Version) -Message 'Add/Remove Programs version should match the package'
    Assert-Release -Condition ([System.IO.Path]::GetFullPath([string]$entry.InstallLocation).TrimEnd('\') -eq $InstallDirectory.TrimEnd('\')) -Message 'Add/Remove Programs install location should match the selected directory'
    Assert-Release -Condition (-not [string]::IsNullOrWhiteSpace([string]$entry.UninstallString)) -Message 'Add/Remove Programs should expose an uninstaller command'
}

function Get-ExpectedWindowsNumericVersion {
    $match = [regex]::Match(
        $Version,
        '^(?<major>0|[1-9]\d*)\.(?<minor>0|[1-9]\d*)\.(?<patch>0|[1-9]\d*)(?:-(?<stage>alpha|beta|rc)\.(?<ordinal>[1-9]\d*))?$'
    )
    if (-not $match.Success) {
        return '0.0.0.0'
    }
    $build = 65535
    if ($match.Groups['stage'].Success) {
        $ordinal = [uint32]$match.Groups['ordinal'].Value
        switch ($match.Groups['stage'].Value) {
            'alpha' { $build = $ordinal }
            'beta' { $build = 10000 + $ordinal }
            'rc' { $build = 20000 + $ordinal }
        }
    }
    return '{0}.{1}.{2}.{3}' -f `
        $match.Groups['major'].Value, `
        $match.Groups['minor'].Value, `
        $match.Groups['patch'].Value, `
        $build
}

Assert-Release -Condition (Test-Path -LiteralPath $ArtifactsRoot -PathType Container) -Message "artifact directory '$ArtifactsRoot' should exist"
$portablePath = Join-Path $ArtifactsRoot "MagicHandy-$artifactVersion-windows-amd64-portable.zip"
$setupPath = Join-Path $ArtifactsRoot "MagicHandy-$artifactVersion-windows-amd64-setup.exe"
$checksumPath = Join-Path $ArtifactsRoot "MagicHandy-$artifactVersion-windows-amd64-SHA256SUMS.txt"
$requiresSetup = $ArtifactPolicy -ne 'PortablePublic'
$requiredArtifacts = @($portablePath, $checksumPath)
if ($requiresSetup) {
    $requiredArtifacts += $setupPath
}
foreach ($path in $requiredArtifacts) {
    Assert-Release -Condition (Test-Path -LiteralPath $path -PathType Leaf) -Message "expected artifact '$path' should exist"
}
if (-not $requiresSetup) {
    Assert-Release -Condition (-not (Test-Path -LiteralPath $setupPath)) -Message 'PortablePublic output must not contain a setup executable'
}
$expectedArtifactNames = @(
    [System.IO.Path]::GetFileName($portablePath),
    [System.IO.Path]::GetFileName($checksumPath)
)
if ($requiresSetup) {
    $expectedArtifactNames += [System.IO.Path]::GetFileName($setupPath)
}
$releaseEntries = @(Get-ChildItem -LiteralPath $ArtifactsRoot -Force)
Assert-Release -Condition ($releaseEntries.Count -eq $expectedArtifactNames.Count) -Message "$ArtifactPolicy output should contain exactly $($expectedArtifactNames.Count) artifacts"
foreach ($entry in $releaseEntries) {
    Assert-Release -Condition (-not $entry.PSIsContainer) -Message "$ArtifactPolicy output must not contain directories"
    Assert-Release -Condition ($entry.Name -in $expectedArtifactNames) -Message "$ArtifactPolicy output contains unexpected artifact '$($entry.Name)'"
}
if ($requiresSetup) {
    $setupVersion = (Get-Item -LiteralPath $setupPath).VersionInfo
    $expectedNumericVersion = Get-ExpectedWindowsNumericVersion
    Assert-Release -Condition ($setupVersion.FileVersion.Trim() -eq $expectedNumericVersion) -Message "setup file version should be $expectedNumericVersion"
    Assert-Release -Condition ($setupVersion.ProductVersion.Trim() -eq $expectedNumericVersion) -Message "setup product version should be $expectedNumericVersion"
    $setupMachine = Get-PEMachine -Path $setupPath
    Assert-Release -Condition ($setupMachine -eq 0x8664) -Message ("setup loader should be x64 (machine 0x8664), got 0x{0:x4}" -f $setupMachine)
    $expectedSetupSignature = if ($ArtifactPolicy -eq 'SignedPublic') {
        [System.Management.Automation.SignatureStatus]::Valid
    } else {
        [System.Management.Automation.SignatureStatus]::NotSigned
    }
    Assert-AuthenticodeStatus -Path $setupPath -ExpectedStatus $expectedSetupSignature -Description 'setup executable' -SignerThumbprint $normalizedSignerThumbprint
}

Write-Host 'Verifying outer artifact checksums...'
$expectedChecksumNames = @([System.IO.Path]::GetFileName($portablePath))
if ($requiresSetup) {
    $expectedChecksumNames += [System.IO.Path]::GetFileName($setupPath)
}
$checksumLines = @(Get-Content -LiteralPath $checksumPath | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
Assert-Release -Condition ($checksumLines.Count -eq $expectedChecksumNames.Count) -Message "$ArtifactPolicy checksum file should cover exactly $($expectedChecksumNames.Count) distributable artifact(s)"
$checksummedNames = @()
foreach ($line in $checksumLines) {
    Assert-Release -Condition ($line -match '^([0-9a-f]{64})  (.+)$') -Message "checksum line '$line' should use SHA256SUMS format"
    $checksumName = [string]$Matches[2]
    Assert-Release -Condition ($checksumName -eq [System.IO.Path]::GetFileName($checksumName)) -Message "checksum target '$checksumName' must be one canonical artifact filename"
    Assert-Release -Condition ($checksumName -in $expectedChecksumNames) -Message "checksum target '$checksumName' is not an expected distributable artifact"
    Assert-Release -Condition ($checksumName -notin $checksummedNames) -Message "checksum target '$checksumName' is duplicated"
    $checksummedNames += $checksumName
    $artifact = Join-Path $ArtifactsRoot $checksumName
    $actual = (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLowerInvariant()
    Assert-Release -Condition ($actual -eq $Matches[1]) -Message "outer checksum for '$checksumName' should match"
}
foreach ($expectedName in $expectedChecksumNames) {
    Assert-Release -Condition ($expectedName -in $checksummedNames) -Message "checksum file should cover '$expectedName'"
}

$testRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("magichandy-release-test-" + [Guid]::NewGuid().ToString('N'))
$app = $null
$customInstall = ''
$defaultInstall = ''
$ownsCustomInstall = $false
$ownsDefaultInstall = $false
$startupLogs = Join-Path $ArtifactsRoot 'lifecycle-logs'
New-Item -ItemType Directory -Force -Path $testRoot | Out-Null
try {
    Write-Host 'Verifying portable payload and provenance...'
    $expanded = Join-Path $testRoot 'portable'
    Expand-Archive -LiteralPath $portablePath -DestinationPath $expanded
    $executables = @(Get-ChildItem -LiteralPath $expanded -Filter 'magichandy.exe' -File -Recurse)
    Assert-Release -Condition ($executables.Count -eq 1) -Message 'portable archive should contain one core executable'
    $portableRoot = $executables[0].Directory.FullName
    Assert-Version -Executable $executables[0].FullName
    $payloadExecutables = @(Get-ChildItem -LiteralPath $portableRoot -Filter '*.exe' -File -Recurse)
    $expectedExecutables = @(
        'magichandy.exe',
        'voice-parakeet-worker.exe',
        'voice-openai-tts-worker.exe',
        'voice-elevenlabs-worker.exe',
        'bluetooth-worker.exe'
    )
    Assert-Release -Condition ($payloadExecutables.Count -eq $expectedExecutables.Count) -Message 'portable archive should contain exactly the core, three voice workers, and the Bluetooth worker'
    foreach ($name in $expectedExecutables) {
        Assert-Release -Condition (Test-Path -LiteralPath (Join-Path $portableRoot $name) -PathType Leaf) -Message "portable payload should contain $name beside the core"
    }
    $expectedPayloadSignature = if ($ArtifactPolicy -eq 'SignedPublic') {
        [System.Management.Automation.SignatureStatus]::Valid
    } else {
        [System.Management.Automation.SignatureStatus]::NotSigned
    }
    foreach ($executable in $payloadExecutables) {
        $payloadMachine = Get-PEMachine -Path $executable.FullName
        Assert-Release -Condition ($payloadMachine -eq 0x8664) -Message ("payload executable '$($executable.Name)' should be x64 (machine 0x8664), got 0x{0:x4}" -f $payloadMachine)
        Assert-AuthenticodeStatus -Path $executable.FullName -ExpectedStatus $expectedPayloadSignature -Description "payload executable '$($executable.Name)'" -SignerThumbprint $normalizedSignerThumbprint
        # Scan the exact packaged bytes, including every worker binary.
        # A patched developer toolchain does not prove the artifact is patched.
        & (Join-Path $PSScriptRoot 'Test-GoSecurity.ps1') -Executable $executable.FullName
    }

    foreach ($required in @(
        'scripts\install-tts-module.ps1',
        'scripts\update-tts-module.ps1',
        'scripts\install-llama-runtime.ps1',
        'scripts\build-managed-llama.ps1',
        'scripts\LICENSE-llama.cpp',
        'scripts\install-parakeet-module.ps1',
        'scripts\tts\faster-qwen-server.py',
        'scripts\tts\faster-qwen-constraints.txt',
        'scripts\tts\chatterbox-server.py',
        'scripts\tts\chatterbox-constraints.txt',
        'scripts\tts\runtime-probe.py',
        'scripts\tts\hub_xet.py',
        'scripts\tts\tts_stream.py',
        'SOURCE.txt',
        'docs\update-checks.md',
        'docs\versioning-and-releases.md',
        'release-manifest.json'
    )) {
        Assert-Release -Condition (Test-Path -LiteralPath (Join-Path $portableRoot $required) -PathType Leaf) -Message "portable payload should contain $required"
    }

    $manifest = Get-Content -LiteralPath (Join-Path $portableRoot 'release-manifest.json') -Raw | ConvertFrom-Json
    Assert-Release -Condition ([string]$manifest.product -eq 'MagicHandy') -Message 'manifest product should be MagicHandy'
    Assert-Release -Condition ([string]$manifest.version -eq $Version) -Message 'manifest version should match the package'
    Assert-Release -Condition ([string]$manifest.commit -eq $Commit) -Message 'manifest commit should match the package'
    Assert-Release -Condition ([string]$manifest.source_state -eq $ExpectedSourceState) -Message "manifest source state should be $ExpectedSourceState"
    Assert-Release -Condition ([string]$manifest.license -eq 'GPL-3.0-only') -Message 'manifest should identify the project license'
    foreach ($file in $manifest.files) {
        $path = Join-Path $portableRoot ([string]$file.path).Replace('/', '\')
        Assert-Release -Condition (Test-Path -LiteralPath $path -PathType Leaf) -Message "manifest file '$($file.path)' should exist"
        $actual = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant()
        Assert-Release -Condition ($actual -eq [string]$file.sha256) -Message "manifest hash for '$($file.path)' should match"
    }

    if (-not $ExerciseInstaller) {
        Write-Host "Windows release payload verification passed ($ArtifactPolicy)." -ForegroundColor Green
        return
    }

    & (Join-Path $PSScriptRoot 'Test-ReleaseStartup.ps1') -Executable $executables[0].FullName -TestRoot (Join-Path $testRoot 'startup regression')
    Write-Host 'Exercising custom install path, shortcuts, upgrade, and retained-data uninstall...'
    $customInstall = Join-Path $testRoot 'custom install'
    $customData = Join-Path $testRoot 'upgrade data'
    $userDesktopShortcut = Join-Path ([Environment]::GetFolderPath('Desktop')) 'MagicHandy.lnk'
    $userStartShortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'MagicHandy\MagicHandy.lnk'
    $currentUserUninstall = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$appID"
    foreach ($path in @($userDesktopShortcut, $userStartShortcut, $currentUserUninstall)) {
        Assert-Release -Condition (-not (Test-Path -LiteralPath $path)) -Message "installer smoke requires no pre-existing MagicHandy entry at '$path'"
    }
    $ownsCustomInstall = $true
    Invoke-ReleaseProcess -FilePath $setupPath -Description 'Current-user custom-path setup' -ArgumentList @(
        '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/CURRENTUSER', '/TASKS="desktopicon"', ('/DIR="{0}"' -f $customInstall)
    )
    $customExecutable = Join-Path $customInstall 'magichandy.exe'
    Assert-Release -Condition (Test-Path -LiteralPath $customExecutable -PathType Leaf) -Message 'custom path should contain the app executable'
    Assert-Version -Executable $customExecutable
    Assert-Release -Condition (Test-Path -LiteralPath $userDesktopShortcut -PathType Leaf) -Message 'selected desktop shortcut should be created'
    Assert-Release -Condition (Test-Path -LiteralPath $userStartShortcut -PathType Leaf) -Message 'Start Menu shortcut should be created'
    Assert-UninstallEntry -RegistryPath $currentUserUninstall -InstallDirectory $customInstall

    & $customExecutable -data-dir $customData -set-ui-locale ja -set-chat-locale ja -complete-setup
    if ($LASTEXITCODE -ne 0) {
        throw 'Could not seed upgrade-persistence settings.'
    }
    $port = Get-AvailableLoopbackPort
    $app = Start-ReleaseTestApp -Executable $customExecutable -Port $port -DataDirectory $customData -LogDirectory $startupLogs -Stage 'custom-install'
    try {
        Wait-MagicHandyReady -Port $port -Process $app
        Invoke-ReleaseProcess -FilePath $setupPath -Description 'Active-process over-install' -ArgumentList @(
            '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/CURRENTUSER', '/CLOSEAPPLICATIONS', '/TASKS="desktopicon"', ('/DIR="{0}"' -f $customInstall)
        )
        Assert-Release -Condition ($app.WaitForExit(15000)) -Message 'over-install should close the running app'
        $port = Get-AvailableLoopbackPort
        $app = Start-ReleaseTestApp -Executable $customExecutable -Port $port -DataDirectory $customData -LogDirectory $startupLogs -Stage 'custom-upgrade'
        Wait-MagicHandyReady -Port $port -Process $app
        $state = Invoke-RestMethod -Uri "http://127.0.0.1:$port/api/state" -TimeoutSec 5
        Assert-Release -Condition ([string]$state.settings.ui.locale -eq 'ja' -and [bool]$state.settings.ui.setup_completed) -Message 'over-install should preserve app-owned settings'
        $customUninstaller = Get-Uninstaller -InstallDirectory $customInstall
        Invoke-ReleaseProcess -FilePath $customUninstaller -Description 'Keep-data uninstall' -ArgumentList @(
            '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/KEEPUSERDATA'
        )
        Assert-Release -Condition ($app.WaitForExit(30000)) -Message 'uninstall should gracefully stop the running custom-path app'
    } finally {
        if ($null -ne $app -and -not $app.HasExited) {
            Stop-Process -Id $app.Id -Force
            $app.WaitForExit()
        }
    }
    Assert-Release -Condition (-not (Test-Path -LiteralPath $customInstall)) -Message 'uninstall should remove the selected install directory'
    Assert-Release -Condition (Test-Path -LiteralPath (Join-Path $customData 'magichandy.db') -PathType Leaf) -Message 'explicit keep-data uninstall should preserve app data'
    Assert-Release -Condition (-not (Test-Path -LiteralPath $userDesktopShortcut)) -Message 'uninstall should remove the desktop shortcut'
    Assert-Release -Condition (-not (Test-Path -LiteralPath $userStartShortcut)) -Message 'uninstall should remove the Start Menu shortcut'
    Assert-Release -Condition (-not (Test-Path -LiteralPath $currentUserUninstall)) -Message 'uninstall should remove the current-user Add/Remove Programs entry'
    $ownsCustomInstall = $false

    if (-not $ExerciseDefaultInstall) {
        Write-Host 'Windows installer lifecycle verification passed.' -ForegroundColor Green
        return
    }

    Write-Host 'Exercising Program Files default, clean uninstall, and clean reinstall...'
    $defaultInstall = Join-Path $env:ProgramFiles 'MagicHandy'
    $defaultData = Join-Path ([Environment]::GetFolderPath('ApplicationData')) 'MagicHandy'
    $commonDesktopShortcut = Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'MagicHandy.lnk'
    $commonStartShortcut = Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'MagicHandy\MagicHandy.lnk'
    $machineUninstall = "HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$appID"
    foreach ($path in @($defaultInstall, $defaultData, $commonDesktopShortcut, $commonStartShortcut, $machineUninstall)) {
        Assert-Release -Condition (-not (Test-Path -LiteralPath $path)) -Message "clean-install smoke refuses to overwrite existing state at '$path'"
    }

    $ownsDefaultInstall = $true
    Invoke-ReleaseProcess -FilePath $setupPath -Description 'Default Program Files setup' -ArgumentList @(
        '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/ALLUSERS', '/TASKS="desktopicon"'
    )
    $defaultExecutable = Join-Path $defaultInstall 'magichandy.exe'
    Assert-Release -Condition (Test-Path -LiteralPath $defaultExecutable -PathType Leaf) -Message 'default setup should install under Program Files'
    Assert-Version -Executable $defaultExecutable
    Assert-Release -Condition (Test-Path -LiteralPath $commonDesktopShortcut -PathType Leaf) -Message 'all-users desktop shortcut should be created when selected'
    Assert-Release -Condition (Test-Path -LiteralPath $commonStartShortcut -PathType Leaf) -Message 'all-users Start Menu shortcut should be created'
    Assert-UninstallEntry -RegistryPath $machineUninstall -InstallDirectory $defaultInstall

    & $defaultExecutable -set-ui-locale ja -set-chat-locale ja -complete-setup
    if ($LASTEXITCODE -ne 0) {
        throw 'Could not seed default app data for clean-uninstall acceptance.'
    }
    [System.IO.File]::WriteAllText((Join-Path $defaultData 'stale-reinstall-marker.txt'), 'must be removed')
    $externalMarker = Join-Path $testRoot 'external-user-owned-media.txt'
    [System.IO.File]::WriteAllText($externalMarker, 'must be preserved')
    $port = Get-AvailableLoopbackPort
    $app = $null
    try {
        $app = Start-ReleaseTestApp -Executable $defaultExecutable -Port $port -LogDirectory $startupLogs -Stage 'default-install'
        Wait-MagicHandyReady -Port $port -Process $app
        $defaultUninstaller = Get-Uninstaller -InstallDirectory $defaultInstall
        Invoke-ReleaseProcess -FilePath $defaultUninstaller -Description 'Clean uninstall' -ArgumentList @(
            '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/PURGEUSERDATA'
        )
        Assert-Release -Condition ($app.WaitForExit(30000)) -Message 'uninstall should gracefully stop the running app and its managed workers'
    } finally {
        if ($null -ne $app -and -not $app.HasExited) {
            Stop-Process -Id $app.Id -Force
            $app.WaitForExit()
        }
    }
    foreach ($path in @($defaultInstall, $defaultData, $commonDesktopShortcut, $commonStartShortcut, $machineUninstall)) {
        Assert-Release -Condition (-not (Test-Path -LiteralPath $path)) -Message "clean uninstall should remove '$path'"
    }
    Assert-Release -Condition (Test-Path -LiteralPath $externalMarker -PathType Leaf) -Message 'clean uninstall should not remove user-owned paths outside app data'
    $ownsDefaultInstall = $false

    $ownsDefaultInstall = $true
    Invoke-ReleaseProcess -FilePath $setupPath -Description 'Clean reinstall' -ArgumentList @(
        '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/ALLUSERS', '/NOICONS'
    )
    $port = Get-AvailableLoopbackPort
    $app = Start-ReleaseTestApp -Executable $defaultExecutable -Port $port -LogDirectory $startupLogs -Stage 'clean-reinstall'
    try {
        Wait-MagicHandyReady -Port $port -Process $app
        $state = Invoke-RestMethod -Uri "http://127.0.0.1:$port/api/state" -TimeoutSec 5
        Assert-Release -Condition (-not [bool]$state.settings.ui.setup_completed) -Message 'reinstall after purge should start with guided setup incomplete'
        Assert-Release -Condition ([string]$state.settings.ui.locale -eq 'en') -Message 'reinstall after purge should use default settings'
    } finally {
        if ($null -ne $app -and -not $app.HasExited) {
            Stop-Process -Id $app.Id -Force
            $app.WaitForExit()
        }
    }
    $defaultUninstaller = Get-Uninstaller -InstallDirectory $defaultInstall
    Invoke-ReleaseProcess -FilePath $defaultUninstaller -Description 'Final clean uninstall' -ArgumentList @(
        '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/PURGEUSERDATA'
    )
    foreach ($path in @($defaultInstall, $defaultData, $commonDesktopShortcut, $commonStartShortcut, $machineUninstall)) {
        Assert-Release -Condition (-not (Test-Path -LiteralPath $path)) -Message "final cleanup should remove '$path'"
    }
    Assert-Release -Condition (Test-Path -LiteralPath $externalMarker -PathType Leaf) -Message 'final cleanup should preserve user-owned paths outside app data'
    $ownsDefaultInstall = $false

    Write-Host 'Windows release install, uninstall, and clean-reinstall acceptance passed.' -ForegroundColor Green
} finally {
    if ($null -ne $app -and -not $app.HasExited) {
        Stop-Process -Id $app.Id -Force -ErrorAction SilentlyContinue
        $app.WaitForExit()
    }
    foreach ($cleanup in @(
        [pscustomobject]@{ Owned = $ownsCustomInstall; Directory = $customInstall; DataSwitch = '/KEEPUSERDATA' },
        [pscustomobject]@{ Owned = $ownsDefaultInstall; Directory = $defaultInstall; DataSwitch = '/PURGEUSERDATA' }
    )) {
        if (-not $cleanup.Owned -or [string]::IsNullOrWhiteSpace([string]$cleanup.Directory)) {
            continue
        }
        $uninstaller = Get-ChildItem -LiteralPath $cleanup.Directory -Filter 'unins*.exe' -File -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($null -ne $uninstaller) {
            try {
                Start-Process -FilePath $uninstaller.FullName -ArgumentList @(
                    '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', [string]$cleanup.DataSwitch
                ) -Wait -ErrorAction Stop | Out-Null
            } catch {
                Write-Warning "Release-test cleanup could not run '$($uninstaller.FullName)': $_"
            }
        }
    }
    if (Test-Path -LiteralPath $testRoot) {
        Remove-Item -LiteralPath $testRoot -Recurse -Force
    }
}
