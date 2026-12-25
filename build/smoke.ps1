# Starts the built game on Windows, checks that it draws its board and hosts a
# match, and saves a screenshot to dist\smoke.png.
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
$game = Start-Process dist\ChainReaction.exe -ArgumentList "-host", "-name", "Ada" -PassThru
try {
    Start-Sleep -Seconds 12
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $area = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $shot = New-Object System.Drawing.Bitmap $area.Width, $area.Height
    [System.Drawing.Graphics]::FromImage($shot).CopyFromScreen(0, 0, 0, 0, $shot.Size)
    $shot.Save((Join-Path (Get-Location) "dist\smoke.png"))

    $game.Refresh()
    if ($game.HasExited) { throw "the game exited with code $($game.ExitCode)" }
    # A window alone proves little, since a failure to start shows a message box.
    # Orange orbs on the demo board can only come from a working renderer.
    $orange = 0
    for ($y = 0; $y -lt $shot.Height; $y += 3) {
        for ($x = 0; $x -lt $shot.Width; $x += 3) {
            $c = $shot.GetPixel($x, $y)
            if ($c.R -gt 150 -and $c.R -gt 1.4 * $c.G -and $c.G -gt 1.4 * $c.B) { $orange++ }
        }
    }
    Write-Output "::notice::$orange orange samples in a $($shot.Width)x$($shot.Height) screenshot"
    if ($orange -lt 100) { throw "the game did not draw its board" }
    $client = New-Object System.Net.Sockets.TcpClient
    $client.Connect("127.0.0.1", 47820)
    $client.Close()
}
finally {
    if (-not $game.HasExited) { $game.Kill() }
}
