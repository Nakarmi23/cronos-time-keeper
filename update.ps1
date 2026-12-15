# Update the Cronos you already have, on Windows, to the latest stable
# release.
#
#   irm https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/update.ps1 | iex
#
# It updates the cronos.exe that runs (the one Get-Command finds) where it
# is, and works for every version, including v0.3.0 and earlier, which
# have no `cronos update`, and while Cronos is open. It takes no options:
# it only ever moves to the newest stable release.
#
# Downloading, verifying and replacing the binary is left to install.ps1,
# run with CRONOS_INSTALL_DIR set to that copy's folder.
# $env:CRONOS_INSTALL_SCRIPT, the path of a local install.ps1 to run
# instead of the one on main, is for testing.

# Everything runs from Update-Cronos, so a download cut off halfway
# through `irm | iex` runs nothing.
function Update-Cronos {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest is far slower with it
    # Windows PowerShell 5.1 may default to TLS 1.0, which GitHub refuses.
    [Net.ServicePointManager]::SecurityProtocol =
        [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $repo = 'Nakarmi23/cronos-time-keeper'
    $installUrl = "https://raw.githubusercontent.com/$repo/main/install.ps1"

    # ConvertTo-CronosVersion turns what `cronos --version` prints
    # ("cronos version 0.3.0" for a release, "cronos version v0.3.0" for a
    # go install copy, "cronos version dev" for a build with no version)
    # into a version with a leading v, or returns the last word as is.
    function ConvertTo-CronosVersion([string]$out) {
        $v = (($out.Trim()) -split '\s+')[-1]
        if ($v -match '^\d') { return "v$v" }
        return $v
    }

    # Split-Version splits vMAJOR.MINOR.PATCH[-prerelease][+build].
    function Split-Version([string]$v) {
        if ($v -notmatch '^v?(\d+)\.(\d+)\.(\d+)(?:-([^+]*))?(?:\+.*)?$') { return $null }
        return @([long]$Matches[1], [long]$Matches[2], [long]$Matches[3], [string]$Matches[4])
    }

    # Test-Newer reports whether version candidate is newer than installed. A
    # prerelease (including a go install pseudo-version) is older than its
    # release.
    function Test-Newer([string]$candidate, [string]$installed) {
        $c = Split-Version $candidate
        $i = Split-Version $installed
        for ($n = 0; $n -lt 3; $n++) {
            if ($c[$n] -gt $i[$n]) { return $true }
            if ($c[$n] -lt $i[$n]) { return $false }
        }
        # Index 3 is the prerelease, '' for a release.
        return ($i[3] -ne '' -and $c[3] -eq '')
    }

    function Get-CronosVersion([string]$exe) {
        # No 2>$null: Windows PowerShell 5.1 turns redirected stderr into
        # errors, which stop the script.
        $out = & $exe --version
        if ($LASTEXITCODE -ne 0 -or -not $out) {
            throw "cronos update: couldn't run $exe --version"
        }
        return ConvertTo-CronosVersion ([string]($out | Select-Object -First 1))
    }

    $cmd = Get-Command cronos -CommandType Application -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if (-not $cmd) {
        throw "cronos update: Cronos isn't installed. Use install.ps1: https://github.com/$repo#install-script"
    }
    # Follow a symlink to the binary itself, so it's replaced, not the link.
    $path = $cmd.Source
    $item = Get-Item -LiteralPath $path
    if ($item.LinkType -eq 'SymbolicLink' -and $item.Target) {
        $target = @($item.Target)[0]
        if (-not [IO.Path]::IsPathRooted($target)) {
            $target = Join-Path (Split-Path -Parent $path) $target
        }
        $path = (Resolve-Path -LiteralPath $target).ProviderPath
    }
    if ((Split-Path -Leaf $path) -ne 'cronos.exe') {
        throw "cronos update: $($cmd.Source) is $path, which isn't cronos.exe; update it the way you installed it"
    }
    $dir = Split-Path -Parent $path

    $current = Get-CronosVersion $path
    if ($current -eq 'dev') {
        throw "cronos update: $path is a build with no version (built from source); rebuild it, or install a release with install.ps1"
    }
    if (-not (Split-Version $current)) {
        throw "cronos update: $path reports version '$current', which isn't a release version"
    }

    # Read the tag from where /releases/latest redirects to, which avoids
    # the API and its rate limit. That's always the latest stable release.
    $req = [Net.WebRequest]::Create("https://github.com/$repo/releases/latest")
    $req.AllowAutoRedirect = $false
    $resp = $req.GetResponse()
    try { $location = $resp.Headers['Location'] } finally { $resp.Close() }
    $latest = ($location -split '/')[-1]
    if (-not (Split-Version $latest) -or -not $latest.StartsWith('v')) {
        throw "cronos update: couldn't find the latest release (got '$location')"
    }

    if (-not (Test-Newer $latest $current)) {
        Write-Host "Already up to date ($current)"
        return
    }

    # Check the folder is writable before downloading anything.
    $probe = Join-Path $dir (".cronos-update-" + [Guid]::NewGuid().ToString('N'))
    try {
        [IO.File]::WriteAllText($probe, '')
    }
    catch {
        Write-Host "Cronos $current at $path can be updated to $latest, but you can't write to $dir."
        Write-Host "Open PowerShell as Administrator and run:"
        Write-Host ""
        Write-Host "  `$env:CRONOS_INSTALL_DIR = '$($dir -replace "'", "''")'; irm $installUrl | iex"
        Write-Host ""
        throw "cronos update: can't write to $dir"
    }
    Remove-Item -Force -LiteralPath $probe -ErrorAction SilentlyContinue

    if ($env:CRONOS_INSTALL_SCRIPT) {
        $installScript = Get-Content -Raw -LiteralPath $env:CRONOS_INSTALL_SCRIPT
    }
    else {
        $installScript = (Invoke-WebRequest -UseBasicParsing $installUrl).Content
    }

    Write-Host "Updating Cronos $current at $path to $latest..."
    $savedVersion = $env:CRONOS_VERSION
    $savedDir = $env:CRONOS_INSTALL_DIR
    try {
        $env:CRONOS_VERSION = $latest
        $env:CRONOS_INSTALL_DIR = $dir
        & ([scriptblock]::Create($installScript))
    }
    finally {
        $env:CRONOS_VERSION = $savedVersion
        $env:CRONOS_INSTALL_DIR = $savedDir
    }

    $after = Get-CronosVersion $path
    if ($after -ne $latest) {
        throw "cronos update: expected $path to be $latest after the update, but it reports $after"
    }

    Write-Host "Updated Cronos $current $([char]0x2192) $latest"
    Write-Host "https://github.com/$repo/releases/tag/$latest"
}

Update-Cronos
