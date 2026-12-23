& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $base = $env:MEAW_RELEASE_URL
    if (!$base) { $base = 'https://github.com/MAXxDEVIL/meaw-ai/releases/latest/download' }
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw 'Meaw requires Windows x64 or ARM64.' }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        $checksums = Join-Path $tmp 'checksums.txt'
        try {
            Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile $checksums
        } catch {
            throw 'Cannot download checksums. Check connectivity and whether a release is published.'
        }
        $pattern = "^([0-9a-f]{64})\s+(meaw_[0-9][0-9A-Za-z.-]*_windows_${arch}\.zip)$"
        $entries = @(Select-String -LiteralPath $checksums -Pattern $pattern)
        if ($entries.Count -ne 1) { throw "Expected one checksum for Windows/$arch." }
        $groups = $entries[0].Matches[0].Groups
        $archive = $groups[2].Value
        $zip = Join-Path $tmp 'archive.zip'
        Invoke-WebRequest -UseBasicParsing "$base/$archive" -OutFile $zip
        if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $groups[1].Value) {
            throw "SHA-256 mismatch for $archive."
        }

        $bin = Join-Path $env:LOCALAPPDATA 'Programs\meaw'
        $exe = Join-Path $bin 'meaw.exe'
        Expand-Archive -LiteralPath $zip -DestinationPath $tmp
        New-Item -ItemType Directory -Path $bin -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $tmp 'meaw.exe') -Destination $exe -Force
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if ($bin -notin ($userPath -split ';')) {
            $newPath = (@($userPath, $bin) | Where-Object { $_ }) -join ';'
            [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        }
        if ($bin -notin ($env:Path -split ';')) { $env:Path += ";$bin" }
        & $exe --version
        if ($LASTEXITCODE -ne 0) { throw 'Meaw version check failed.' }
        Write-Host "Installed $exe"
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force
    }
}
