# Helper for record.sh (by Nasalifya Simbeye). Runs on Windows from WSL.
#   -Mode start  -Out file.mp4     begin recording the whole screen with ffmpeg
#   -Mode stop                     stop recording and tidy the file
#   -Mode left                     snap the window in front to the left half
#   -Mode right  -Url http://...   open the app in a window on the right half
param([Parameter(Mandatory=$true)][string]$Mode, [string]$Out, [string]$Url)
Add-Type -AssemblyName System.Windows.Forms
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class NQRec {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int ht, bool r);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
}
"@
[NQRec]::SetProcessDPIAware() | Out-Null
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$W = [int]($b.Width - ($b.Width % 2)); $H = [int]($b.Height - ($b.Height % 2))
$half = [int]($W / 2)
$tmp = [System.IO.Path]::GetTempPath()
$pidFile = Join-Path $tmp "nq-ffmpeg.pid"
$prof = Join-Path $tmp "nq-rec-profile"

function Find-Edge {
  foreach ($p in @("$env:ProgramFiles (x86)\Microsoft\Edge\Application\msedge.exe", "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe", "$env:ProgramFiles\Google\Chrome\Application\chrome.exe")) { if (Test-Path $p) { return $p } }
  return $null
}

switch ($Mode) {
  "start" {
    $ff = (Get-Command ffmpeg.exe -ErrorAction SilentlyContinue).Source
    if (-not $ff) { Write-Error "ffmpeg.exe not found. In PowerShell run:  winget install Gyan.FFmpeg   then open a new terminal"; exit 1 }
    $raw = $Out + ".part.mp4"
    $args = @("-y","-f","gdigrab","-framerate","30","-draw_mouse","0","-offset_x","$($b.X)","-offset_y","$($b.Y)","-video_size","${W}x${H}","-i","desktop",
              "-c:v","libx264","-preset","veryfast","-crf","20","-pix_fmt","yuv420p","-movflags","frag_keyframe+empty_moov+default_base_moof",$raw)
    $p = Start-Process -FilePath $ff -ArgumentList $args -WindowStyle Hidden -PassThru
    Set-Content -Path $pidFile -Value "$($p.Id)|$raw|$Out"
    Write-Output "recording ${W}x${H}"
  }
  "stop" {
    if (-not (Test-Path $pidFile)) { Write-Error "no recording in progress"; exit 1 }
    $id, $raw, $final = (Get-Content $pidFile).Split("|")
    Stop-Process -Id ([int]$id) -Force -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 2
    $ff = (Get-Command ffmpeg.exe).Source
    & $ff -y -loglevel error -i $raw -c copy -movflags +faststart $final
    if (Test-Path $final) { Remove-Item $raw -Force; Write-Output $final } else { Write-Output $raw }
    Remove-Item $pidFile -Force
  }
  "left" {
    Start-Sleep -Milliseconds 600
    $h = [NQRec]::GetForegroundWindow()
    [NQRec]::ShowWindow($h, 9) | Out-Null
    [NQRec]::MoveWindow($h, $b.X, $b.Y, $half, $H, $true) | Out-Null
  }
  "right" {
    $edge = Find-Edge
    if (-not $edge) { Write-Error "Edge or Chrome not found"; exit 1 }
    Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like "*nq-rec-profile*" } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
    Start-Sleep -Milliseconds 500
    Start-Process -FilePath $edge -ArgumentList @("--app=$Url","--user-data-dir=$prof","--no-first-run","--disable-features=Translate","--window-position=$($b.X + $half),$($b.Y)","--window-size=$half,$H")
  }
}
