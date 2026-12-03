#Requires -Version 5.1
<#
.SYNOPSIS
    Read-only verification of the FileForge file associations written by the NSIS installer.

.DESCRIPTION
    The harness reads the association table from the installer source
    (build/windows/nsis/wails_tools.nsh), so it checks what the installer writes
    instead of a duplicated guess. For every curated extension it verifies:

      * the extension key Software\Classes\.<ext> points at the FileForge class
      * the FileForge.<Type> class exists with a DefaultIcon and an open command
      * shell\open\command launches the installed executable with "%1"

    Run it after installing, and again with -AfterUninstall to prove that
    uninstall removed the FileForge class keys and stopped pointing the extension
    keys at FileForge. It only reads the registry: no admin rights, no writes, so
    it is safe to run repeatedly.

    ApplicationOpenedWithFile routing cannot be asserted read-only: the Wails
    event is delivered at runtime after Explorer starts the process and has no
    registry value to inspect. The runbook for that manual step is printed at the
    end of every run.

.PARAMETER ExePath
    The installed fileforge-desktop.exe. When supplied, every open command must
    point at exactly this file. When omitted, the command must point at the
    executable name declared by the installer (PRODUCT_EXECUTABLE).

.PARAMETER RepoRoot
    Repository root. Defaults to the parent directory of this script.

.PARAMETER AfterUninstall
    Assert that uninstall removed the FileForge class keys and that no extension
    key still points at FileForge, instead of verifying an installed app.

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\verify-associations.ps1 -ExePath "C:\Program Files\FileForge\FileForge Desktop\fileforge-desktop.exe"

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\verify-associations.ps1 -AfterUninstall
#>
[CmdletBinding()]
param(
    [string]$ExePath,
    [string]$RepoRoot = (Split-Path -Parent $PSScriptRoot),
    [switch]$AfterUninstall
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ([System.Environment]::OSVersion.Platform -ne [System.PlatformID]::Win32NT) {
    Write-Output 'SKIP: the Windows association harness only runs on Windows.'
    exit 2
}

$NshPath = Join-Path $RepoRoot 'build/windows/nsis/wails_tools.nsh'
$ProjectNsiPath = Join-Path $RepoRoot 'build/windows/nsis/project.nsi'
$GoSourcePath = Join-Path $RepoRoot 'internal/app/openfiles.go'

$Rows = New-Object -TypeName 'System.Collections.Generic.List[object]'
$Failures = 0

function Add-Row {
    param(
        [ValidateSet('PASS', 'FAIL', 'INFO')][string]$Status,
        [string]$Check,
        [string]$Detail
    )
    $Rows.Add([pscustomobject]@{ Status = $Status; Check = $Check; Detail = $Detail }) | Out-Null
    if ($Status -eq 'FAIL') { $script:Failures = $script:Failures + 1 }
}

function Add-Pass {
    param([string]$Check, [string]$Detail)
    Add-Row -Status 'PASS' -Check $Check -Detail $Detail
}

function Add-Fail {
    param([string]$Check, [string]$Detail)
    Add-Row -Status 'FAIL' -Check $Check -Detail $Detail
}

function Add-Info {
    param([string]$Check, [string]$Detail)
    Add-Row -Status 'INFO' -Check $Check -Detail $Detail
}

function Get-RegistryRoot {
    param(
        [ValidateSet('HKLM', 'HKCU')][string]$Hive,
        [ValidateSet('Registry32', 'Registry64')][string]$View
    )
    if ($Hive -eq 'HKLM') {
        $hiveEnum = [Microsoft.Win32.RegistryHive]::LocalMachine
    } else {
        $hiveEnum = [Microsoft.Win32.RegistryHive]::CurrentUser
    }
    return [Microsoft.Win32.RegistryKey]::OpenBaseKey($hiveEnum, [Microsoft.Win32.RegistryView]$View)
}

function Test-RegistryKey {
    param(
        [ValidateSet('HKLM', 'HKCU')][string]$Hive,
        [string]$SubKey,
        [ValidateSet('Registry32', 'Registry64')][string]$View
    )
    $root = Get-RegistryRoot -Hive $Hive -View $View
    try {
        $key = $root.OpenSubKey($SubKey, $false)
        if ($null -eq $key) { return $false }
        $key.Dispose()
        return $true
    } finally {
        $root.Dispose()
    }
}

function Get-RegistryValue {
    param(
        [ValidateSet('HKLM', 'HKCU')][string]$Hive,
        [string]$SubKey,
        [string]$Name,
        [ValidateSet('Registry32', 'Registry64')][string]$View
    )
    $root = Get-RegistryRoot -Hive $Hive -View $View
    try {
        $key = $root.OpenSubKey($SubKey, $false)
        if ($null -eq $key) { return $null }
        try {
            return $key.GetValue($Name, $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        } finally {
            $key.Dispose()
        }
    } finally {
        $root.Dispose()
    }
}

# Every view the installer might have written: an admin install uses HKLM, a
# per-user install uses HKCU, and NSIS can land in either registry view.
$Locations = @(
    [pscustomobject]@{ Hive = 'HKLM'; View = 'Registry64' },
    [pscustomobject]@{ Hive = 'HKLM'; View = 'Registry32' },
    [pscustomobject]@{ Hive = 'HKCU'; View = 'Registry64' },
    [pscustomobject]@{ Hive = 'HKCU'; View = 'Registry32' }
)

if (-not (Test-Path -LiteralPath $NshPath)) {
    Write-Output ("ERROR: installer source not found: {0}" -f $NshPath)
    exit 2
}

$nsh = Get-Content -LiteralPath $NshPath -Raw

# The installer is the source of truth: read the APP_ASSOCIATE table instead of
# maintaining a second copy of the extension -> class mapping.
$associationPattern = '!insertmacro\s+APP_ASSOCIATE\s+"(?<ext>[^"]+)"\s+"(?<class>[^"]+)"\s+"(?<description>[^"]*)"'
$Associations = @()
foreach ($match in [regex]::Matches($nsh, $associationPattern)) {
    $Associations += [pscustomobject]@{
        Extension   = $match.Groups['ext'].Value
        ClassName   = $match.Groups['class'].Value
        Description = $match.Groups['description'].Value
    }
}

if ($Associations.Count -eq 0) {
    Add-Fail 'installer: APP_ASSOCIATE' 'no associations parsed from wails_tools.nsh'
}

# PRODUCT_EXECUTABLE is an NSIS define; project.nsi may override wails_tools.nsh.
function Get-NsisDefines {
    param([string]$Text)
    $map = @{}
    foreach ($match in [regex]::Matches($Text, '(?m)^\s*!define\s+(?<name>[A-Za-z0-9_]+)\s+"(?<value>[^"]*)"')) {
        $map[$match.Groups['name'].Value] = $match.Groups['value'].Value
    }
    return $map
}

function Expand-NsisDefine {
    param([string]$Value, [hashtable]$Defines)
    $expanded = $Value
    for ($i = 0; $i -lt 8; $i++) {
        $changed = $false
        foreach ($name in @($Defines.Keys)) {
            $token = '${' + $name + '}'
            if ($expanded.Contains($token)) {
                $expanded = $expanded.Replace($token, [string]$Defines[$name])
                $changed = $true
            }
        }
        if (-not $changed) { break }
    }
    return $expanded
}

$defines = Get-NsisDefines -Text $nsh
if (Test-Path -LiteralPath $ProjectNsiPath) {
    $projectDefines = Get-NsisDefines -Text (Get-Content -LiteralPath $ProjectNsiPath -Raw)
    foreach ($name in $projectDefines.Keys) { $defines[$name] = $projectDefines[$name] }
}
$productExecutable = ''
if ($defines.ContainsKey('PRODUCT_EXECUTABLE')) {
    $productExecutable = Expand-NsisDefine -Value $defines['PRODUCT_EXECUTABLE'] -Defines $defines
}
if ($productExecutable -eq '') {
    $productExecutable = 'fileforge-desktop.exe'
}

$executionLevel = 'admin'
if ($defines.ContainsKey('REQUEST_EXECUTION_LEVEL')) {
    $executionLevel = $defines['REQUEST_EXECUTION_LEVEL']
}
$scope = 'machine-wide (HKLM)'
if ($executionLevel -ne 'admin') { $scope = 'per-user (HKCU)' }

Add-Info 'installer: parsed' ("{0} APP_ASSOCIATE entries" -f $Associations.Count)
Add-Info 'installer: executable' $productExecutable
Add-Info 'installer: scope' ("REQUEST_EXECUTION_LEVEL={0} -> {1}" -f $executionLevel, $scope)

# The curated list lives in Go. Cross-check it so a new association in one file
# without the other fails here, on Windows, without running the Go test suite.
$curatedFromGo = $null
if (Test-Path -LiteralPath $GoSourcePath) {
    $goSource = Get-Content -LiteralPath $GoSourcePath -Raw
    $block = [regex]::Match($goSource, 'var\s+OpenFileExtensions\s*=\s*\[\]string\{(?<body>[^}]*)\}')
    if ($block.Success) {
        $curatedFromGo = @(
            [regex]::Matches($block.Groups['body'].Value, '"(?<ext>\.[A-Za-z0-9]+)"') |
                ForEach-Object { $_.Groups['ext'].Value.TrimStart('.') } |
                Sort-Object -Unique
        )
    }
}
if ($null -eq $curatedFromGo) {
    Add-Fail 'source: curated list' 'could not parse OpenFileExtensions from internal/app/openfiles.go'
} else {
    $installedExtensions = @($Associations | ForEach-Object { $_.Extension } | Sort-Object -Unique)
    $diff = @(Compare-Object -ReferenceObject $curatedFromGo -DifferenceObject $installedExtensions)
    if ($diff.Count -eq 0) {
        Add-Pass 'source: curated list' ("{0} extensions match openfiles.go" -f $curatedFromGo.Count)
    } else {
        $details = ($diff | ForEach-Object {
            if ($_.SideIndicator -eq '<=') { "missing from installer: $($_.InputObject)" }
            else { "missing from openfiles.go: $($_.InputObject)" }
        }) -join '; '
        Add-Fail 'source: curated list' $details
    }
}

# Uninstall must have a matching APP_UNASSOCIATE for every class it creates.
foreach ($association in $Associations) {
    $expect = '!insertmacro APP_UNASSOCIATE "{0}" "{1}"' -f $association.Extension, $association.ClassName
    if ($nsh.IndexOf($expect, [System.StringComparison]::Ordinal) -lt 0) {
        Add-Fail ("uninstall: {0}" -f $association.Extension) "no APP_UNASSOCIATE for $($association.ClassName)"
    }
}
if ($Failures -eq 0) {
    Add-Pass 'uninstall: macros' 'every class has an APP_UNASSOCIATE entry'
}

function Get-ExtensionState {
    param([string]$Extension, [string]$ClassName)
    $states = @()
    foreach ($location in $Locations) {
        $subKey = 'Software\Classes\.' + $Extension
        if (Test-RegistryKey -Hive $location.Hive -SubKey $subKey -View $location.View) {
            $current = Get-RegistryValue -Hive $location.Hive -SubKey $subKey -Name '' -View $location.View
            $states += [pscustomobject]@{
                Hive    = $location.Hive
                View    = $location.View
                Current = [string]$current
                Points  = ([string]$current -eq $ClassName)
            }
        }
    }
    return $states
}

function Test-ClassKeyAnywhere {
    param([string]$ClassName)
    $subKey = 'Software\Classes\' + $ClassName
    foreach ($location in $Locations) {
        if (Test-RegistryKey -Hive $location.Hive -SubKey $subKey -View $location.View) {
            return $location
        }
    }
    return $null
}

function Get-CommandExecutable {
    param([string]$Command)
    if ([string]::IsNullOrWhiteSpace($Command)) { return $null }
    $pattern = '^\s*"?(?<exe>.+?)"?\s+"?%1"?\s*$'
    $match = [regex]::Match($Command, $pattern)
    if (-not $match.Success) { return $null }
    return $match.Groups['exe'].Value.Trim()
}

if ($AfterUninstall) {
    foreach ($association in $Associations) {
        $check = 'uninstall: ' + $association.Extension
        $states = @(Get-ExtensionState -Extension $association.Extension -ClassName $association.ClassName)
        $stillPointing = @($states | Where-Object { $_.Points })
        $className = Test-ClassKeyAnywhere -ClassName $association.ClassName

        if ($stillPointing.Count -eq 0 -and $null -eq $className) {
            Add-Pass $check ("class {0} removed, extension no longer points at it" -f $association.ClassName)
        } else {
            $parts = @()
            if ($null -ne $className) {
                $parts += ("class still present in {0}/{1}" -f $className.Hive, $className.View)
            }
            foreach ($state in $stillPointing) {
                $parts += ("{0}/{1} still points at {2}" -f $state.Hive, $state.View, $state.Current)
            }
            Add-Fail $check ($parts -join '; ')
        }

        # APP_UNASSOCIATE restores the previous association and deletes the class
        # key; it leaves the <Class>_backup value behind. That value is inert.
        $backupName = $association.ClassName + '_backup'
        foreach ($state in $states) {
            $subKey = 'Software\Classes\.' + $association.Extension
            $backup = Get-RegistryValue -Hive $state.Hive -SubKey $subKey -Name $backupName -View $state.View
            if ($null -ne $backup) {
                Add-Info ("uninstall: {0} backup" -f $association.Extension) `
                    ("{0}/{1} keeps {2}={3} (inert, written by APP_UNASSOCIATE)" -f $state.Hive, $state.View, $backupName, $backup)
            }
        }
    }

    if ($ExePath -and $ExePath.Trim() -ne '') {
        $installDir = Split-Path -Parent $ExePath
        if (Test-Path -LiteralPath $installDir) {
            Add-Fail 'uninstall: install dir' ("{0} still exists" -f $installDir)
        } else {
            Add-Pass 'uninstall: install dir' ("{0} removed" -f $installDir)
        }
    } else {
        Add-Info 'uninstall: install dir' 'pass -ExePath to assert the install folder is gone'
    }

    # Automated proxy for "user data untouched": the uninstaller never removes
    # the shell folders. File-level survival of a converted document is the
    # manual step printed below, because the harness cannot know its path.
    $userFolders = @(
        @{ Kind = [Environment+SpecialFolder]::MyDocuments; Label = 'Documents' },
        @{ Kind = [Environment+SpecialFolder]::Desktop; Label = 'Desktop' }
    )
    foreach ($entry in $userFolders) {
        $folder = [Environment]::GetFolderPath($entry.Kind)
        if ([string]::IsNullOrWhiteSpace($folder)) {
            Add-Info ("user data: {0}" -f $entry.Label) 'folder path is not defined in this profile'
        } elseif (Test-Path -LiteralPath $folder) {
            Add-Pass ("user data: {0}" -f $entry.Label) ("{0} still exists" -f $folder)
        } else {
            Add-Fail ("user data: {0}" -f $entry.Label) ("{0} is missing after uninstall" -f $folder)
        }
    }
} else {
    foreach ($association in $Associations) {
        $check = 'install: ' + $association.Extension
        $states = @(Get-ExtensionState -Extension $association.Extension -ClassName $association.ClassName)
        $registered = @($states | Where-Object { $_.Points })

        if ($registered.Count -eq 0) {
            $observed = @()
            foreach ($location in $Locations) {
                $subKey = 'Software\Classes\.' + $association.Extension
                if (Test-RegistryKey -Hive $location.Hive -SubKey $subKey -View $location.View) {
                    $current = Get-RegistryValue -Hive $location.Hive -SubKey $subKey -Name '' -View $location.View
                    $shown = [string]$current
                    if ([string]::IsNullOrEmpty($shown)) { $shown = '(empty)' }
                    $observed += ("{0}/{1}->{2}" -f $location.Hive, $location.View, $shown)
                }
            }
            if ($observed.Count -eq 0) {
                Add-Fail $check ("no Software\Classes\.{0} key; expected class {1}" -f $association.Extension, $association.ClassName)
            } else {
                Add-Fail $check ("does not point at {0}; found {1}" -f $association.ClassName, ($observed -join ', '))
            }
            continue
        }

        $location = $registered[0]
        $classSubKey = 'Software\Classes\' + $association.ClassName
        if (-not (Test-RegistryKey -Hive $location.Hive -SubKey $classSubKey -View $location.View)) {
            Add-Fail $check ("class key {0} is missing in {1}/{2}" -f $association.ClassName, $location.Hive, $location.View)
            continue
        }

        $icon = Get-RegistryValue -Hive $location.Hive -SubKey ($classSubKey + '\DefaultIcon') -Name '' -View $location.View
        $shell = Get-RegistryValue -Hive $location.Hive -SubKey ($classSubKey + '\shell') -Name '' -View $location.View
        $commandText = Get-RegistryValue -Hive $location.Hive -SubKey ($classSubKey + '\shell\open') -Name '' -View $location.View
        $command = Get-RegistryValue -Hive $location.Hive -SubKey ($classSubKey + '\shell\open\command') -Name '' -View $location.View
        $description = Get-RegistryValue -Hive $location.Hive -SubKey $classSubKey -Name '' -View $location.View

        $problems = @()
        if ([string]::IsNullOrWhiteSpace([string]$description)) { $problems += 'empty class description' }
        if ([string]::IsNullOrWhiteSpace([string]$icon)) { $problems += 'missing DefaultIcon' }
        if ([string]$shell -ne 'open') { $problems += ("shell verb is '{0}'" -f $shell) }
        if ([string]::IsNullOrWhiteSpace([string]$commandText)) { $problems += 'missing shell\open label' }

        $commandExe = Get-CommandExecutable -Command ([string]$command)
        if ($null -eq $commandExe) {
            $problems += ("open command does not end in `"%1`": {0}" -f $command)
        } else {
            if ($ExePath -and $ExePath.Trim() -ne '') {
                $expectedPath = [System.IO.Path]::GetFullPath($ExePath)
                $actualPath = [System.IO.Path]::GetFullPath($commandExe)
                if (-not $actualPath.Equals($expectedPath, [System.StringComparison]::OrdinalIgnoreCase)) {
                    $problems += ("command points at {0}, expected {1}" -f $actualPath, $expectedPath)
                }
            } elseif ([System.IO.Path]::GetFileName($commandExe) -ne $productExecutable) {
                $problems += ("command points at {0}, expected {1}" -f $commandExe, $productExecutable)
            }
            if (-not (Test-Path -LiteralPath $commandExe)) {
                $problems += ("executable not found: {0}" -f $commandExe)
            }
        }

        if ($problems.Count -eq 0) {
            Add-Pass $check ("{0} -> {1} ({2}/{3})" -f $association.Extension, $association.ClassName, $location.Hive, $location.View)
        } else {
            Add-Fail $check ($problems -join '; ')
        }
    }
}

$Rows | Format-Table -AutoSize -Property Status, Check, Detail | Out-String -Width 240 | Write-Output

Write-Output ''
if ($AfterUninstall) {
    Write-Output 'MANUAL STEP - user data (not automated):'
    Write-Output '  Open the folder where you converted a file before uninstalling and confirm the file is still there.'
    Write-Output '  Uninstall removes managed app data (%LOCALAPPDATA%\FileForge, %APPDATA%\fileforge, the preview'
    Write-Output '  cache and the WebView2 profile) by design. Files you saved elsewhere are never touched.'
} else {
    Write-Output 'MANUAL STEP - ApplicationOpenedWithFile (not automated):'
    Write-Output '  1. Launch the installed FileForge once so its window exists.'
    Write-Output '  2. In Explorer, double-click a sample .pdf, or right-click it > Open with > FileForge.'
    Write-Output '     Expect the PDF Optimize page with the file queued; no job starts by itself.'
    Write-Output '  3. Select two .png files, right-click > Open with > FileForge. Both must queue in order.'
    Write-Output '  This cannot be asserted read-only: Wails delivers common:ApplicationOpenedWithFile at'
    Write-Output '  runtime after Explorer starts the process, and no registry value represents it.'
}

Write-Output ''
if ($Failures -gt 0) {
    Write-Output ("RESULT: {0} failing check(s)" -f $Failures)
    exit 1
}

Write-Output 'RESULT: all checks passed'
exit 0
