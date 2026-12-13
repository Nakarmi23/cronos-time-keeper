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
# PATH if it isn't there yet. A cronos.exe that is running is renamed
# aside rather than overwritten, so nothing needs closing first; the
# renamed copy is removed on the next run.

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

        # Remove copies renamed aside by an earlier run. One that is still
        # running stays locked, so it's left alone without failing.
        Get-ChildItem -Path $dir -Filter 'cronos.exe.*.old' -ErrorAction SilentlyContinue |
            Remove-Item -Force -ErrorAction SilentlyContinue

        # Windows won't overwrite a running cronos.exe but lets it be
        # renamed, so move any existing copy aside before the new one goes in.
        $exe = Join-Path $dir 'cronos.exe'
        $aside = $null
        if (Test-Path -LiteralPath $exe) {
            $aside = "$exe.$([Guid]::NewGuid().ToString('N')).old"
            Move-Item -LiteralPath $exe -Destination $aside
        }
        try {
            Copy-Item -Force (Join-Path $tmp 'x\cronos.exe') $exe
        }
        catch {
            # Put the original back if the new one couldn't be placed.
            if ($aside) {
                Remove-Item -LiteralPath $exe -Force -ErrorAction SilentlyContinue
                Move-Item -LiteralPath $aside -Destination $exe -Force
            }
            throw
        }
        if ($aside) { Remove-Item -LiteralPath $aside -Force -ErrorAction SilentlyContinue }
    }
    finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }

    Write-Host "Installed Cronos $version to $(Join-Path $dir 'cronos.exe')"

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @($userPath -split ';' | Where-Object { $_ })
    if ($entries -notcontains $dir) {
        [Environment]::SetEnvironmentVariable('Path', (($entries + $dir) -join ';'), 'User')
        $env:Path = "$env:Path;$dir"
        Write-Host "Added $dir to your user PATH. Open a new terminal to use cronos there."
    }
}

Install-Cronos
