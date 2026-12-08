# Saves a PNG of the window that is currently in front (your terminal or VS Code).
# Used by capture.sh from WSL. Usage: powershell -File shot.ps1 -Out C:\path\file.png
param([Parameter(Mandatory=$true)][string]$Out, [int]$DelayMs = 400)
Add-Type -AssemblyName System.Drawing
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class NQWin {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("dwmapi.dll")] public static extern int DwmGetWindowAttribute(IntPtr h, int attr, out RECT r, int size);
}
"@
[NQWin]::SetProcessDPIAware() | Out-Null
Start-Sleep -Milliseconds $DelayMs
$h = [NQWin]::GetForegroundWindow()
$r = New-Object NQWin+RECT
# 9 = DWMWA_EXTENDED_FRAME_BOUNDS: the visible window without its invisible shadow border
if ([NQWin]::DwmGetWindowAttribute($h, 9, [ref]$r, [System.Runtime.InteropServices.Marshal]::SizeOf($r)) -ne 0) {
  [NQWin]::GetWindowRect($h, [ref]$r) | Out-Null
}
$w = $r.Right - $r.Left; $ht = $r.Bottom - $r.Top
if ($w -lt 100 -or $ht -lt 100) { Write-Error "No usable window found"; exit 1 }
$bmp = New-Object System.Drawing.Bitmap $w, $ht
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($r.Left, $r.Top, 0, 0, $bmp.Size)
$bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose(); $bmp.Dispose()
