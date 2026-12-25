# Starts the built game on Windows, checks that it opens its window and hosts a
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
    if ($game.MainWindowHandle -eq 0) { throw "the game has no window" }
    $client = New-Object System.Net.Sockets.TcpClient
    $client.Connect("127.0.0.1", 47820)
    $client.Close()
}
finally {
    if (-not $game.HasExited) { $game.Kill() }
}
