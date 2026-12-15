# Install Cronos on Windows from the GitHub release.
#
#   irm https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/install.ps1 | iex
#
# Options, as environment variables set before running it:
#   $env:CRONOS_VERSION      release to install, e.g. v0.1.0 (default: latest)
#   $env:CRONOS_INSTALL_DIR  where to put cronos.exe
#                            (default: %LOCALAPPDATA%\Programs\cronos)
#
# The archive is checked against the release's checksums.txt before
# anything is installed, and the install directory is added to the user
# PATH if it isn't there yet. Re-running over a running cronos.exe renames
# the existing copy aside and removes it on a later run.

# Everything runs from Install-Cronos, so a download cut off halfway
# through `irm | iex` runs nothing.
function Install-Cronos {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest is far slower with it
    # Windows PowerShell 5.1 may default to TLS 1.0, which GitHub refuses.
    [Net.ServicePointManager]::SecurityProtocol =
        [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $repo = 'Nakarmi23/cronos-time-keeper'

    # An x86 PowerShell on 64-bit Windows reports the real CPU in
    # PROCESSOR_ARCHITEW6432.
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "cronos install: unsupported architecture: $cpu" }
    }

    $version = $env:CRONOS_VERSION
    if (-not $version) {
        # Read the tag from where /releases/latest redirects to, which
        # avoids the API and its rate limit.
        $req = [Net.WebRequest]::Create("https://github.com/$repo/releases/latest")
        $req.AllowAutoRedirect = $false
        $resp = $req.GetResponse()
        try { $location = $resp.Headers['Location'] } finally { $resp.Close() }
        $version = ($location -split '/')[-1]
        if ($version -notmatch '^v\d') {
            throw "cronos install: couldn't find the latest release (got '$location')"
        }
    }
    if (-not $version.StartsWith('v')) { $version = "v$version" }

    $dir = $env:CRONOS_INSTALL_DIR
    if (-not $dir) { $dir = Join-Path $env:LOCALAPPDATA 'Programs\cronos' }

    $archive = "cronos_$($version.TrimStart('v'))_windows_$arch.zip"
    $base = "https://github.com/$repo/releases/download/$version"

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("cronos-" + [Guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Downloading Cronos $version for windows/$arch..."
        Invoke-WebRequest -UseBasicParsing "$base/$archive" -OutFile (Join-Path $tmp $archive)
        Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

        $line = Get-Content (Join-Path $tmp 'checksums.txt') |
            Where-Object { ($_ -split '\s+')[1] -eq $archive } |
            Select-Object -First 1
        if (-not $line) { throw "cronos install: $archive isn't listed in checksums.txt" }
        $want = ($line -split '\s+')[0]
        $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash
        if ($want -ne $got) { # -ne ignores case, and Get-FileHash is upper case
            throw "cronos install: checksum mismatch for $archive (want $want, got $got)"
        }

        Expand-Archive -Path (Join-Path $tmp $archive) -DestinationPath (Join-Path $tmp 'x')
        New-Item -ItemType Directory -Force -Path $dir | Out-Null

        # Overwrite cronos.exe, replacing a running copy. Windows won't
        # overwrite or delete an exe still in use, so the existing one is
        # renamed aside first and a leftover from an earlier run is swept up.
        Get-ChildItem -Path $dir -Filter 'cronos.exe.*.old' -ErrorAction SilentlyContinue |
            ForEach-Object { Remove-Item -Force $_.FullName -ErrorAction SilentlyContinue }
        $dest = Join-Path $dir 'cronos.exe'
        $aside = $null
        if (Test-Path $dest) {
            # A running exe can be renamed, just not overwritten.
            $aside = "$dest.$([Guid]::NewGuid().ToString('N')).old"
            Move-Item -Force $dest $aside
        }
        try {
            Copy-Item -Force (Join-Path $tmp 'x\cronos.exe') $dest
        }
        catch {
            # Restore the original if the new copy didn't take, then rethrow.
            if ($aside) {
                try {
                    Remove-Item -Force $dest -ErrorAction SilentlyContinue
                    Move-Item -Force $aside $dest
                }
                catch {
                    throw "cronos install: couldn't restore the original copy from $aside ($_.Exception.Message)"
                }
            }
            throw
        }
        if ($aside) { Remove-Item -Force $aside -ErrorAction SilentlyContinue }
    }
    finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }

    Write-Host "Installed Cronos $version to $(Join-Path $dir 'cronos.exe')"

    # A folder already on the system PATH, such as one Cronos was updated
    # in, stays off the user PATH.
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $machinePath = [Environment]::GetEnvironmentVariable('Path', 'Machine')
    $entries = @($userPath -split ';' | Where-Object { $_ })
    $machineEntries = @($machinePath -split ';' | Where-Object { $_ })
    if ($entries -notcontains $dir -and $machineEntries -notcontains $dir) {
        [Environment]::SetEnvironmentVariable('Path', (($entries + $dir) -join ';'), 'User')
        $env:Path = "$env:Path;$dir"
        Write-Host "Added $dir to your user PATH. Open a new terminal to use cronos there."
    }
}

Install-Cronos
